package repositorios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// El CRM lista contactos y las empresas a las que pertenecen.
//
// Un contacto en la lista tiene que contar, de un vistazo, con quién se está
// hablando: si la conversación sigue abierta, cuántos negocios tiene vivos y
// a qué empresa pertenece. Por eso la consulta une contactos, conversaciones
// y negocios en vez de dejar que la interfaz haga cuentas.

// ErrEmpresaNoExiste = la empresa pedida no está o no es de este dueño.
var ErrEmpresaNoExiste = errors.New("la empresa no existe")

// FiltroContactos son los filtros del listado del CRM.
type FiltroContactos struct {
	Busqueda   string
	Empresa    string // id de empresa; vacio = todas
	Etiqueta   string
	SinLeer    bool
	OptOut     bool // solo los que PIDIERON que no les escriban
	ConEmpresa bool
	Limite     int
	Offset     int
}

// ContactoListado es un contacto con su contexto comercial.
type ContactoListado struct {
	JID              string
	Numero           string
	Nombre           string
	Alias            string
	Notas            string
	Bloqueado        bool
	Recusa           *time.Time
	Campos           map[string]any
	EmpresaID        *string
	EmpresaNombre    string
	Etiquetas        []string
	NoLeidos         int
	UltimoTexto      string
	UltimoAt         *time.Time
	NegociosAbiertos int
	Creado           time.Time
	Actualizado      time.Time
}

// Empresa es una ficha de empresa con la cuenta de contactos y negocios.
type Empresa struct {
	ID               string
	Nombre           string
	Identificacion   string
	Sector           string
	Telefono         string
	Notas            string
	Campos           map[string]any
	Contactos        int
	NegociosAbiertos int
	Creado           time.Time
	Actualizado      time.Time
}

// RepoCRM agrupa las consultas del CRM: contactos y empresas.
type RepoCRM struct{ pool *pgxpool.Pool }

func NuevoRepoCRM(pool *pgxpool.Pool) *RepoCRM { return &RepoCRM{pool: pool} }

const columnasContactoListado = `
  c.jid,
  coalesce(c.num, ''),
  coalesce(c.nombre, ''),
  coalesce(c.alias, ''),
  coalesce(c.notas, ''),
  c.bloqueado,
  c.recusa_marketing,
  c.campos,
  c.empresa_id,
  coalesce(e.nombre, ''),
  coalesce(cv.etiquetas, '{}'::text[]),
  coalesce(cv.no_leidos, 0),
  coalesce(cv.ultimo_mensaje_texto, ''),
  cv.ultimo_mensaje_at,
  (select count(*) from negocios n where n.contacto_jid = c.jid and n.estado = 'abierto')::int,
  c.creado,
  c.actualizado`

func leerContactoListado(fila pgx.Row) (ContactoListado, error) {
	var c ContactoListado
	err := fila.Scan(
		&c.JID, &c.Numero, &c.Nombre, &c.Alias, &c.Notas,
		&c.Bloqueado, &c.Recusa, &c.Campos, &c.EmpresaID, &c.EmpresaNombre,
		&c.Etiquetas, &c.NoLeidos, &c.UltimoTexto, &c.UltimoAt,
		&c.NegociosAbiertos, &c.Creado, &c.Actualizado,
	)
	return c, err
}

// ListarContactos devuelve la página de contactos y el total que hay sin filtro
// de página, para que la interfaz pueda decir "40 de 132".
func (r *RepoCRM) ListarContactos(ctx context.Context, filtro FiltroContactos) ([]ContactoListado, int, error) {
	condiciones := []string{"c.jid is not null"}
	args := []any{}
	// Anexa un valor y devuelve su marcador ($1, $2...).
	posición := func() string {
		args = append(args, nil)
		return fmt.Sprintf("$%d", len(args))
	}

	if busqueda := strings.TrimSpace(filtro.Busqueda); busqueda != "" {
		patron := "%" + busqueda + "%"
		p1, p2, p3, p4 := posición(), posición(), posición(), posición()
		args[len(args)-4], args[len(args)-3], args[len(args)-2], args[len(args)-1] = patron, patron, patron, patron
		condiciones = append(condiciones, fmt.Sprintf(
			"(c.nombre ilike %s or c.alias ilike %s or coalesce(c.num, '') ilike %s or coalesce(e.nombre, '') ilike %s)",
			p1, p2, p3, p4))
	}
	if empresa := strings.TrimSpace(filtro.Empresa); empresa != "" {
		p := posición()
		args[len(args)-1] = empresa
		condiciones = append(condiciones, fmt.Sprintf("c.empresa_id = %s::uuid", p))
	}
	if etiqueta := strings.TrimSpace(filtro.Etiqueta); etiqueta != "" {
		p := posición()
		args[len(args)-1] = etiqueta
		condiciones = append(condiciones, fmt.Sprintf(
			"%s = any (coalesce(cv.etiquetas, '{}'::text[]))", p))
	}
	if filtro.SinLeer {
		condiciones = append(condiciones, "coalesce(cv.no_leidos, 0) > 0")
	}
	if filtro.OptOut {
		condiciones = append(condiciones, "c.recusa_marketing is not null")
	}
	if filtro.ConEmpresa {
		condiciones = append(condiciones, "c.empresa_id is not null")
	}

	donde := " where " + strings.Join(condiciones, " and ")

	var total int
	if err := r.pool.QueryRow(ctx, `
		select count(*)
		from contacts c
		left join empresas e on e.id = c.empresa_id
		left join conversations cv on cv.chat_jid = c.jid`+donde, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limite := filtro.Limite
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	args = append(args, limite)
	limitePos := len(args)
	args = append(args, filtro.Offset)

	filas, err := r.pool.Query(ctx, `
		select `+columnasContactoListado+`
		from contacts c
		left join empresas e on e.id = c.empresa_id
		left join conversations cv on cv.chat_jid = c.jid`+donde+`
		order by coalesce(cv.ultimo_mensaje_at, c.creado) desc nulls last, c.jid
		limit $`+fmt.Sprint(limitePos)+` offset $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer filas.Close()

	contactos := make([]ContactoListado, 0, limite)
	for filas.Next() {
		contacto, err := leerContactoListado(filas)
		if err != nil {
			return nil, 0, err
		}
		contactos = append(contactos, contacto)
	}
	return contactos, total, filas.Err()
}

// ListarEmpresas devuelve las empresas con su número de contactos y negocios.
func (r *RepoCRM) ListarEmpresas(ctx context.Context, ownerID, busqueda string) ([]Empresa, error) {
	condiciones := []string{"not e.archivada"}
	args := []any{}
	if texto := strings.TrimSpace(busqueda); texto != "" {
		args = append(args, "%"+texto+"%")
		condiciones = append(condiciones, fmt.Sprintf(
			"(e.nombre ilike $%d or e.identificacion ilike $%d or e.sector ilike $%d)",
			len(args), len(args), len(args)))
	}
	args = append(args, ownerID)
	condiciones = append(condiciones, fmt.Sprintf("e.owner_id = $%d", len(args)))

	filas, err := r.pool.Query(ctx, `
		select e.id, e.nombre, e.identificacion, e.sector, e.telefono, e.notas, e.campos,
		  (select count(*) from contacts c where c.empresa_id = e.id)::int,
		  (select count(*) from negocios n join contacts c2 on c2.jid = n.contacto_jid
		   where c2.empresa_id = e.id and n.estado = 'abierto')::int,
		  e.creado, e.actualizado
		from empresas e
		where `+strings.Join(condiciones, " and ")+`
		order by e.nombre`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	empresas := make([]Empresa, 0, 8)
	for filas.Next() {
		var e Empresa
		if err := filas.Scan(&e.ID, &e.Nombre, &e.Identificacion, &e.Sector, &e.Telefono,
			&e.Notas, &e.Campos, &e.Contactos, &e.NegociosAbiertos, &e.Creado, &e.Actualizado); err != nil {
			return nil, err
		}
		empresas = append(empresas, e)
	}
	return empresas, filas.Err()
}

// CrearEmpresa da de alta una empresa y devuelve la ficha con su id.
func (r *RepoCRM) CrearEmpresa(ctx context.Context, ownerID, nombre, identificacion, sector, telefono, notas string, campos map[string]any) (Empresa, error) {
	if strings.TrimSpace(nombre) == "" {
		return Empresa{}, errors.New("la empresa necesita un nombre")
	}
	if campos == nil {
		campos = map[string]any{}
	}
	var e Empresa
	err := r.pool.QueryRow(ctx, `
		insert into empresas (owner_id, nombre, identificacion, sector, telefono, notas, campos)
		values ($1, $2, $3, $4, $5, $6, $7::jsonb)
		returning id, nombre, identificacion, sector, telefono, notas, campos, creado, actualizado`,
		ownerID, strings.TrimSpace(nombre), identificacion, sector, telefono, notas, jsonbTexto(campos)).
		Scan(&e.ID, &e.Nombre, &e.Identificacion, &e.Sector, &e.Telefono, &e.Notas, &e.Campos, &e.Creado, &e.Actualizado)
	if err != nil {
		return Empresa{}, err
	}
	return e, nil
}

// CambioEmpresa: nil = no tocar ese campo.
type CambioEmpresa struct {
	Nombre         *string
	Identificacion *string
	Sector         *string
	Telefono       *string
	Notas          *string
	Campos         map[string]any
	Archivada      *bool
}

// ActualizarEmpresa cambia los campos indicados de una empresa.
//
// El SQL se arma a mano porque con el protocolo simple de pgx un parametro
// jsonb nulo no sabe de que tipo es: cada campo opcional es su propio
// "coalesce($n, columna)".
func (r *RepoCRM) ActualizarEmpresa(ctx context.Context, ownerID, id string, cambio CambioEmpresa) (Empresa, error) {
	args := []any{ownerID, id}
	conjunto := []string{"actualizado = now()"}
	anotar := func(columna string, valor any) {
		args = append(args, valor)
		conjunto = append(conjunto, fmt.Sprintf("%s = coalesce($%d, %s)", columna, len(args), columna))
	}
	if cambio.Nombre != nil {
		anotar("nombre", *cambio.Nombre)
	}
	if cambio.Identificacion != nil {
		anotar("identificacion", *cambio.Identificacion)
	}
	if cambio.Sector != nil {
		anotar("sector", *cambio.Sector)
	}
	if cambio.Telefono != nil {
		anotar("telefono", *cambio.Telefono)
	}
	if cambio.Notas != nil {
		anotar("notas", *cambio.Notas)
	}
	if cambio.Archivada != nil {
		anotar("archivada", *cambio.Archivada)
	}
	if cambio.Campos != nil {
		args = append(args, jsonbTexto(cambio.Campos))
		conjunto = append(conjunto, fmt.Sprintf("campos = $%d::jsonb", len(args)))
	}

	var e Empresa
	err := r.pool.QueryRow(ctx, `
		update empresas set `+strings.Join(conjunto, ", ")+`
		where id = $2::uuid and owner_id = $1
		returning id, nombre, identificacion, sector, telefono, notas, campos, creado, actualizado`, args...).
		Scan(&e.ID, &e.Nombre, &e.Identificacion, &e.Sector, &e.Telefono, &e.Notas, &e.Campos, &e.Creado, &e.Actualizado)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Empresa{}, ErrEmpresaNoExiste
		}
		return Empresa{}, err
	}
	return e, nil
}

// AsignarEmpresa pone o quita la empresa de un contacto. empresaID vacío = sin empresa.
func (r *RepoCRM) AsignarEmpresa(ctx context.Context, contactoJID, empresaID string) error {
	if strings.TrimSpace(empresaID) != "" {
		var existe bool
		if err := r.pool.QueryRow(ctx, `select exists (select 1 from empresas where id = $1::uuid)`, empresaID).Scan(&existe); err != nil {
			return err
		}
		if !existe {
			return ErrEmpresaNoExiste
		}
	}
	// Los parametros se mandan por separado: un NULL sin tipo no deja que pgx
	// adivine el OID en el protocolo simple.
	var tag pgconn.CommandTag
	var err error
	if strings.TrimSpace(empresaID) == "" {
		tag, err = r.pool.Exec(ctx, `
			update contacts set empresa_id = null, actualizado = now() where jid = $1`, contactoJID)
	} else {
		tag, err = r.pool.Exec(ctx, `
			update contacts set empresa_id = $2::uuid, actualizado = now() where jid = $1`, contactoJID, empresaID)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrContactoNoExiste
	}
	return nil
}

// ContactosDeEmpresa lista los contactos de una empresa.
func (r *RepoCRM) ContactosDeEmpresa(ctx context.Context, empresaID string) ([]ContactoListado, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasContactoListado+`
		from contacts c
		left join empresas e on e.id = c.empresa_id
		left join conversations cv on cv.chat_jid = c.jid
		where c.empresa_id = $1::uuid
		order by coalesce(cv.ultimo_mensaje_at, c.creado) desc nulls last`, empresaID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	contactos := make([]ContactoListado, 0, 8)
	for filas.Next() {
		contacto, err := leerContactoListado(filas)
		if err != nil {
			return nil, err
		}
		contactos = append(contactos, contacto)
	}
	return contactos, filas.Err()
}
