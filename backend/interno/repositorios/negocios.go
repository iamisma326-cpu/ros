package repositorios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// el negocio: el contacto, la etapa, el valor y su linea de tiempo.
// ver migracion 0026 para el porque de valor nulo y moneda por negocio.
//
// crear, mover y editar reciben la lista de actividades que dejan: la escritura
// del negocio y la de su timeline van en la MISMA transaccion. sin eso, un
// negocio puede aparecer en el tablero sin que nadie sepa de donde salio, y
// "aparecio solo" es como se pierde la confianza en el tablero.

var ErrNegocioNoExiste = errors.New("el negocio no existe")

type Negocio struct {
	ID            int64
	UUID          uuid.UUID
	OwnerID       string
	EmbudoID      int64
	EtapaID       int64
	ContactoJID   string
	Titulo        string
	ValorCentavos *int64
	Moneda        string
	Estado        string
	MotivoPerdida string
	Posicion      float64
	Campos        map[string]any
	Origen        string
	CerradoEn     *time.Time
	Creado        time.Time
	Actualizado   time.Time
}

func (n Negocio) dueno() string { return duenoDe(n.OwnerID) }

// estadoFinal evita que un alta sin estado explicito reviente el check: un
// negocio nace abierto salvo que el servicio diga otra cosa.
func (n Negocio) estadoFinal() string {
	if n.Estado == "" {
		return "abierto"
	}
	return n.Estado
}

// ActividadNueva es una linea de la timeline que se escribe junto al cambio que
// la provoca. el vocabulario lo valida el servicio, no el repositorio.
type ActividadNueva struct {
	Tipo    string
	Payload map[string]any
	Autor   string
}

type Actividad struct {
	ID        int64
	NegocioID int64
	Tipo      string
	Payload   map[string]any
	Autor     string
	Cuando    time.Time
}

// ContactoCRM es la ficha minima que la fase 1 necesita. la fase 2 (migracion
// 0027) le suma telefono verificado, bloqueo y notas.
type ContactoCRM struct {
	JID    string
	Numero string
	Nombre string
	Alias  string
}

type CambioNegocio struct {
	Titulo        *string
	Moneda        *string
	ContactoJID   *string
	Campos        map[string]any
	ValorCentavos *int64
	LimpiarValor  bool
}

const columnasDeNegocio = `n.id, n.uuid, n.owner_id, n.embudo_id, n.etapa_id,
	coalesce(n.contacto_jid, ''), n.titulo, n.valor_centavos, n.moneda, n.estado,
	coalesce(n.motivo_perdida, ''), n.posicion, n.campos, n.origen,
	n.cerrado_en, n.creado, n.actualizado`

func destinosDeNegocio(n *Negocio) []any {
	return []any{
		&n.ID, &n.UUID, &n.OwnerID, &n.EmbudoID, &n.EtapaID,
		&n.ContactoJID, &n.Titulo, &n.ValorCentavos, &n.Moneda, &n.Estado,
		&n.MotivoPerdida, &n.Posicion, &n.Campos, &n.Origen,
		&n.CerradoEn, &n.Creado, &n.Actualizado,
	}
}

func leerNegocio(fila pgx.Row) (Negocio, error) {
	var n Negocio
	err := fila.Scan(destinosDeNegocio(&n)...)
	return n, err
}

// NegociosAbiertos devuelve los del tablero, ya ordenados por etapa y posicion.
// la posicion manda sobre la fecha: ordenar por "creado" hace que el tablero
// cambie cuando alguien reordena a mano.
func (r *RepoVentas) NegociosAbiertos(ctx context.Context, ownerID string, embudoID int64) ([]Negocio, error) {
	ownerID = duenoDe(ownerID)
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeNegocio+`
		from negocios n
		join etapas e on e.id = n.etapa_id
		where n.owner_id = $1 and n.embudo_id = $2 and n.estado = 'abierto'
		order by e.posicion, n.posicion, n.id`, ownerID, embudoID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]Negocio, 0, 64)
	for filas.Next() {
		n, err := leerNegocio(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, n)
	}
	return salida, filas.Err()
}

// NegocioPorID busca un negocio por su id interno. Es lo que usa la agenda
// para poner el nombre del negocio al lado de la tarea.
func (r *RepoVentas) NegocioPorID(ctx context.Context, ownerID string, id int64) (Negocio, error) {
	ownerID = duenoDe(ownerID)
	n, err := leerNegocio(r.pool.QueryRow(ctx, `
		select `+columnasDeNegocio+`
		from negocios n
		where n.id = $1 and n.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Negocio{}, ErrNegocioNoExiste
	}
	return n, err
}

func (r *RepoVentas) NegocioPorUUID(ctx context.Context, ownerID string, id uuid.UUID) (Negocio, error) {
	ownerID = duenoDe(ownerID)
	n, err := leerNegocio(r.pool.QueryRow(ctx, `
		select `+columnasDeNegocio+`
		from negocios n
		where n.uuid = $1 and n.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Negocio{}, ErrNegocioNoExiste
	}
	return n, err
}

func (r *RepoVentas) CrearNegocio(ctx context.Context, n Negocio, actividades []ActividadNueva) (Negocio, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Negocio{}, err
	}
	defer tx.Rollback(ctx)

	creado, err := leerNegocio(tx.QueryRow(ctx, `
		insert into negocios as n (owner_id, embudo_id, etapa_id, contacto_jid, titulo,
		                           valor_centavos, moneda, posicion, campos, origen, estado, cerrado_en)
		values ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9::jsonb, $10, $11, $12)
		returning `+columnasDeNegocio,
		n.dueno(), n.EmbudoID, n.EtapaID, n.ContactoJID, n.Titulo,
		n.ValorCentavos, n.Moneda, n.Posicion, jsonbTexto(n.Campos), n.Origen, n.estadoFinal(), n.CerradoEn))
	if err != nil {
		return Negocio{}, err
	}
	for _, a := range actividades {
		if err := anotarEn(ctx, tx, creado.ID, a); err != nil {
			return Negocio{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Negocio{}, err
	}
	return creado, nil
}

func (r *RepoVentas) ActualizarNegocio(ctx context.Context, ownerID string, id uuid.UUID, cambio CambioNegocio, actividades []ActividadNueva) (Negocio, error) {
	ownerID = duenoDe(ownerID)
	etiquetas := []string{"actualizado = now()"}
	args := []any{id, ownerID}
	poner := func(sql string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(sql, len(args)))
	}
	if cambio.Titulo != nil {
		poner("titulo = $%d", *cambio.Titulo)
	}
	if cambio.Moneda != nil {
		poner("moneda = $%d", *cambio.Moneda)
	}
	if cambio.ContactoJID != nil {
		poner("contacto_jid = nullif($%d, '')", *cambio.ContactoJID)
	}
	if cambio.LimpiarValor {
		etiquetas = append(etiquetas, "valor_centavos = null")
	} else if cambio.ValorCentavos != nil {
		poner("valor_centavos = $%d", *cambio.ValorCentavos)
	}
	if cambio.Campos != nil {
		// se fusiona, no se reemplaza: la pantalla manda solo lo que cambio y
		// pisar el resto borraria campos que nadie toco.
		poner("campos = campos || $%d::jsonb", jsonbTexto(cambio.Campos))
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Negocio{}, err
	}
	defer tx.Rollback(ctx)

	n, err := leerNegocio(tx.QueryRow(ctx, `
		update negocios as n set `+strings.Join(etiquetas, ", ")+`
		where n.uuid = $1 and n.owner_id = $2
		returning `+columnasDeNegocio, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Negocio{}, ErrNegocioNoExiste
	}
	if err != nil {
		return Negocio{}, err
	}
	for _, a := range actividades {
		if err := anotarEn(ctx, tx, n.ID, a); err != nil {
			return Negocio{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Negocio{}, err
	}
	return n, nil
}

func (r *RepoVentas) MoverNegocio(ctx context.Context, ownerID string, id uuid.UUID, etapaID int64, posicion float64, estado string, cerradoEn *time.Time, motivo *string, actividades []ActividadNueva) (Negocio, error) {
	ownerID = duenoDe(ownerID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Negocio{}, err
	}
	defer tx.Rollback(ctx)

	n, err := leerNegocio(tx.QueryRow(ctx, `
		update negocios as n set
			etapa_id = $3,
			posicion = $4,
			estado = $5,
			cerrado_en = $6,
			motivo_perdida = $7,
			actualizado = now()
		where n.uuid = $1 and n.owner_id = $2
		returning `+columnasDeNegocio,
		id, ownerID, etapaID, posicion, estado, cerradoEn, motivo))
	if errors.Is(err, pgx.ErrNoRows) {
		return Negocio{}, ErrNegocioNoExiste
	}
	if err != nil {
		return Negocio{}, err
	}
	for _, a := range actividades {
		if err := anotarEn(ctx, tx, n.ID, a); err != nil {
			return Negocio{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Negocio{}, err
	}
	return n, nil
}

// PrimeraPosicionDeEtapa es la de arriba del todo. quien entra se pone un paso
// por encima, asi el recien llegado se ve sin reescribir a nadie. `excepto`
// excluye al negocio que se esta moviendo para no calcular contra si mismo.
func (r *RepoVentas) PrimeraPosicionDeEtapa(ctx context.Context, etapaID int64, excepto int64) (*float64, error) {
	var posicion *float64
	err := r.pool.QueryRow(ctx, `
		select min(posicion) from negocios
		where etapa_id = $1 and estado = 'abierto' and ($2 = 0 or id <> $2)`,
		etapaID, excepto).Scan(&posicion)
	return posicion, err
}

func (r *RepoVentas) AnotarActividad(ctx context.Context, negocioID int64, a ActividadNueva) error {
	return anotarEn(ctx, r.pool, negocioID, a)
}

// ejecutorDeSQL acepta tanto el pool como una transaccion: la actividad tiene
// que poder escribirse dentro de la misma que el cambio que la provoca.
type ejecutorDeSQL interface {
	Exec(ctx context.Context, sql string, argumentos ...any) (pgconn.CommandTag, error)
}

func anotarEn(ctx context.Context, ejecutor ejecutorDeSQL, negocioID int64, a ActividadNueva) error {
	if a.Payload == nil {
		a.Payload = map[string]any{}
	}
	if a.Autor == "" {
		a.Autor = "sistema"
	}
	_, err := ejecutor.Exec(ctx, `
		insert into negocio_actividades (negocio_id, tipo, payload, autor)
		values ($1, $2, $3::jsonb, $4)`, negocioID, a.Tipo, jsonbTexto(a.Payload), a.Autor)
	return err
}

func (r *RepoVentas) Actividades(ctx context.Context, negocioID int64, limite int) ([]Actividad, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select id, negocio_id, tipo, payload, autor, cuando
		from negocio_actividades
		where negocio_id = $1
		order by cuando desc, id desc
		limit $2`, negocioID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]Actividad, 0, limite)
	for filas.Next() {
		var a Actividad
		if err := filas.Scan(&a.ID, &a.NegocioID, &a.Tipo, &a.Payload, &a.Autor, &a.Cuando); err != nil {
			return nil, err
		}
		salida = append(salida, a)
	}
	return salida, filas.Err()
}

// NegocioAbiertoDe dice si el contacto ya tiene un negocio sin cerrar. Es la
// pregunta que decide si un mensaje entrante abre negocio o no, asi que no puede
// contestar "quizas": devuelve el negocio o nada.
func (r *RepoVentas) NegocioAbiertoDe(ctx context.Context, ownerID, contactoJID string) (Negocio, bool, error) {
	if contactoJID == "" {
		return Negocio{}, false, nil
	}
	n, err := leerNegocio(r.pool.QueryRow(ctx, `
		select `+columnasDeNegocio+`
		from negocios n
		where n.owner_id = $1 and n.contacto_jid = $2 and n.estado = 'abierto'
		order by n.creado desc, n.id desc
		limit 1`, duenoDe(ownerID), contactoJID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Negocio{}, false, nil
	}
	if err != nil {
		return Negocio{}, false, err
	}
	return n, true, nil
}

// DelContacto trae todos los negocios de una persona, abiertos y cerrados. La
// ficha los necesita todos: "ya le vendi dos veces" es informacion, no ruido.
func (r *RepoVentas) DelContacto(ctx context.Context, ownerID, contactoJID string) ([]Negocio, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeNegocio+`
		from negocios n
		where n.owner_id = $1 and n.contacto_jid = $2
		order by n.creado desc, n.id desc`, duenoDe(ownerID), contactoJID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]Negocio, 0, 4)
	for filas.Next() {
		n, err := leerNegocio(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, n)
	}
	return salida, filas.Err()
}

// ActividadesDelContacto junta la timeline de todos sus negocios en una sola
// lista: en la ficha se lee de corrido, no negocio por negocio.
func (r *RepoVentas) ActividadesDelContacto(ctx context.Context, ownerID, contactoJID string, limite int) ([]Actividad, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select a.id, a.negocio_id, a.tipo, a.payload, a.autor, a.cuando
		from negocio_actividades a
		join negocios n on n.id = a.negocio_id
		where n.owner_id = $1 and n.contacto_jid = $2
		order by a.cuando desc, a.id desc
		limit $3`, duenoDe(ownerID), contactoJID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]Actividad, 0, limite)
	for filas.Next() {
		var a Actividad
		if err := filas.Scan(&a.ID, &a.NegocioID, &a.Tipo, &a.Payload, &a.Autor, &a.Cuando); err != nil {
			return nil, err
		}
		salida = append(salida, a)
	}
	return salida, filas.Err()
}

// AsegurarContacto crea la fila de contacts si el jid todavia no existe: la
// clave foranea de negocios.contacto_jid apunta ahi y sin esto el alta falla.
func (r *RepoVentas) AsegurarContacto(ctx context.Context, jid string) error {
	if jid == "" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		insert into contacts (jid) values ($1)
		on conflict (jid) do nothing`, jid)
	return err
}

func (r *RepoVentas) ContactoPorJID(ctx context.Context, jid string) (ContactoCRM, error) {
	var c ContactoCRM
	err := r.pool.QueryRow(ctx, `
		select jid, coalesce(num, ''), coalesce(nombre, ''), coalesce(alias, '')
		from contacts where jid = $1`, jid).
		Scan(&c.JID, &c.Numero, &c.Nombre, &c.Alias)
	if errors.Is(err, pgx.ErrNoRows) {
		return ContactoCRM{JID: jid}, nil
	}
	return c, err
}
