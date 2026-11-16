// repositorio de la boveda: logins, tarjetas, actividad y sesiones.
//
// el repositorio no cifra: recibe y devuelve blobs ya cifrados. separarlo asi
// deja la criptografia en servicios/boveda.go, que es la unica pieza que tiene
// que estar bien, y permite probar el sql sin claves.
package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EntradaBoveda es una fila de boveda_elementos. Secreto y TOTP van cifrados.
type EntradaBoveda struct {
	ID       int64
	UUID     string
	OwnerID  string
	Tipo     string // login | card
	Etiqueta string
	Origen   string
	Usuario  string
	Secreto  []byte
	// TieneSecreto dice si hay secreto guardado sin traerlo: la lista no debe
	// cargar contraseñas para pintar una fila
	TieneSecreto bool
	TieneTOTP    bool
	TOTP         []byte
	Marca        string
	Ultimos4     string
	Titular      string
	CaducaMes    int
	CaducaAno    int
	Creado       time.Time
	Actualizado  time.Time
}

// ActividadBoveda es una fila del registro.
type ActividadBoveda struct {
	ID           int64
	OwnerID      string
	UUID         string
	Momento      time.Time
	Accion       string
	Origen       string
	EntradaID    *int64
	TipoEntrada  string
	Tarea        string
	Motivo       string
	ImporteMinor *int64
	Moneda       string
}

// SesionBoveda es una sesion abierta en un sitio.
type SesionBoveda struct {
	ID       int64
	UUID     string
	Origen   string
	Etiqueta string
	Abierta  time.Time
	Ultima   time.Time
}

type RepoBoveda struct {
	pool *pgxpool.Pool
}

func NuevoRepoBoveda(pool *pgxpool.Pool) *RepoBoveda {
	return &RepoBoveda{pool: pool}
}

// Listar devuelve las entradas del dueno, sin secretos.
func (r *RepoBoveda) Listar(ctx context.Context, ownerID string) ([]EntradaBoveda, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select id, uuid::text, owner_id, tipo, etiqueta, origen, usuario,
		       (secreto is not null) as tiene_secreto, tiene_totp,
		       marca, ultimos4, titular, caduca_mes, caduca_anio,
		       creado, actualizado
		from boveda_elementos
		where owner_id = $1
		order by etiqueta, id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []EntradaBoveda{}
	for filas.Next() {
		var e EntradaBoveda
		if err := filas.Scan(&e.ID, &e.UUID, &e.OwnerID, &e.Tipo, &e.Etiqueta,
			&e.Origen, &e.Usuario, &e.TieneSecreto, &e.TieneTOTP, &e.Marca,
			&e.Ultimos4, &e.Titular, &e.CaducaMes, &e.CaducaAno, &e.Creado,
			&e.Actualizado); err != nil {
			return nil, err
		}
		salida = append(salida, e)
	}
	return salida, filas.Err()
}

// Crear guarda una entrada nueva. el uuid se genera en la base.
func (r *RepoBoveda) Crear(ctx context.Context, e EntradaBoveda) (EntradaBoveda, error) {
	if e.OwnerID == "" {
		e.OwnerID = "dueno"
	}
	err := r.pool.QueryRow(ctx, `
		insert into boveda_elementos (owner_id, tipo, etiqueta, origen, usuario,
			secreto, tiene_totp, totp_cifrado, marca, ultimos4, titular,
			caduca_mes, caduca_anio)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		returning id, uuid::text, creado, actualizado`,
		e.OwnerID, e.Tipo, e.Etiqueta, e.Origen, e.Usuario, e.Secreto,
		e.TieneTOTP, e.TOTP, e.Marca, e.Ultimos4, e.Titular, e.CaducaMes, e.CaducaAno).
		Scan(&e.ID, &e.UUID, &e.Creado, &e.Actualizado)
	e.TieneSecreto = e.Secreto != nil
	return e, err
}

// PorUUID devuelve una entrada con sus secretos cifrados.
func (r *RepoBoveda) PorUUID(ctx context.Context, ownerID, uuid string) (EntradaBoveda, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var e EntradaBoveda
	err := r.pool.QueryRow(ctx, `
		select id, uuid::text, owner_id, tipo, etiqueta, origen, usuario,
		       secreto, tiene_totp, totp_cifrado, marca, ultimos4, titular,
		       caduca_mes, caduca_anio, creado, actualizado
		from boveda_elementos
		where owner_id = $1 and uuid = $2`, ownerID, uuid).
		Scan(&e.ID, &e.UUID, &e.OwnerID, &e.Tipo, &e.Etiqueta, &e.Origen, &e.Usuario,
			&e.Secreto, &e.TieneTOTP, &e.TOTP, &e.Marca, &e.Ultimos4, &e.Titular,
			&e.CaducaMes, &e.CaducaAno, &e.Creado, &e.Actualizado)
	e.TieneSecreto = e.Secreto != nil
	return e, err
}

// Actualizar cambia solo los campos no nulos. los punteros distinguen "no
// tocar" (nil) de "vaciar" (puntero a ""), que es lo que necesita un PATCH.
func (r *RepoBoveda) Actualizar(ctx context.Context, ownerID, uuid string, campos CamposBoveda) (EntradaBoveda, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var e EntradaBoveda
	var tieneSecreto bool
	err := r.pool.QueryRow(ctx, `
		update boveda_elementos set
			etiqueta     = coalesce($3, etiqueta),
			origen       = coalesce($4, origen),
			usuario      = coalesce($5, usuario),
			secreto      = coalesce($6, secreto),
			tiene_totp   = coalesce($7, tiene_totp),
			totp_cifrado = coalesce($8, totp_cifrado),
			marca        = coalesce($9, marca),
			ultimos4     = coalesce($10, ultimos4),
			titular      = coalesce($11, titular),
			caduca_mes   = coalesce($12, caduca_mes),
			caduca_anio  = coalesce($13, caduca_anio),
			actualizado  = now()
		where owner_id = $1 and uuid = $2
		returning id, uuid::text, owner_id, tipo, etiqueta, origen, usuario,
		          (secreto is not null) as tiene_secreto,
		          tiene_totp, marca, ultimos4, titular, caduca_mes, caduca_anio,
		          creado, actualizado`,
		ownerID, uuid, campos.Etiqueta, campos.Origen, campos.Usuario, campos.Secreto,
		campos.TieneTOTP, campos.TOTP, campos.Marca, campos.Ultimos4, campos.Titular,
		campos.CaducaMes, campos.CaducaAno).
		Scan(&e.ID, &e.UUID, &e.OwnerID, &e.Tipo, &e.Etiqueta, &e.Origen, &e.Usuario,
			&tieneSecreto, &e.TieneTOTP, &e.Marca, &e.Ultimos4, &e.Titular,
			&e.CaducaMes, &e.CaducaAno, &e.Creado, &e.Actualizado)
	e.TieneSecreto = tieneSecreto
	return e, err
}

// CamposBoveda son los cambios de un PATCH. nil = no tocar.
type CamposBoveda struct {
	Etiqueta  *string
	Origen    *string
	Usuario   *string
	Secreto   []byte
	TieneTOTP *bool
	TOTP      []byte
	Marca     *string
	Ultimos4  *string
	Titular   *string
	CaducaMes *int
	CaducaAno *int
}

// Borrar quita una entrada del dueno.
func (r *RepoBoveda) Borrar(ctx context.Context, ownerID, uuid string) (bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	tag, err := r.pool.Exec(ctx, `
		delete from boveda_elementos where owner_id = $1 and uuid = $2`, ownerID, uuid)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// Anotar guarda un evento de actividad.
func (r *RepoBoveda) Anotar(ctx context.Context, a ActividadBoveda) error {
	if a.OwnerID == "" {
		a.OwnerID = "dueno"
	}
	// un time.Time cero no es NULL: pasarlo tal cual guardaria 0001-01-01 y
	// coalesce no lo arregla. nil deja que la base ponga now()
	var momento *time.Time
	if !a.Momento.IsZero() {
		momento = &a.Momento
	}
	_, err := r.pool.Exec(ctx, `
		insert into boveda_actividad (owner_id, momento, accion, origen, entrada_id,
			tipo_entrada, tarea, motivo, importe_minor, moneda)
		values ($1, coalesce($2, now()), $3, $4, $5, $6, $7, $8, $9, nullif($10,''))`,
		a.OwnerID, momento, a.Accion, a.Origen, a.EntradaID, a.TipoEntrada,
		a.Tarea, a.Motivo, a.ImporteMinor, a.Moneda)
	return err
}

// Actividad devuelve el registro, filtrando por origen o entrada si se pide.
func (r *RepoBoveda) Actividad(ctx context.Context, ownerID, origen string, entradaUUID string, limite int) ([]ActividadBoveda, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select a.id, a.uuid::text, a.momento, a.accion, a.origen, a.entrada_id,
		       a.tipo_entrada, a.tarea, a.motivo, a.importe_minor, coalesce(a.moneda,'')
		from boveda_actividad a
		left join boveda_elementos e on e.id = a.entrada_id
		where a.owner_id = $1
		  and ($2 = '' or a.origen = $2)
		  and ($3 = '' or e.uuid::text = $3)
		order by a.momento desc, a.id desc
		limit $4`, ownerID, origen, entradaUUID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []ActividadBoveda{}
	for filas.Next() {
		var a ActividadBoveda
		if err := filas.Scan(&a.ID, &a.UUID, &a.Momento, &a.Accion, &a.Origen,
			&a.EntradaID, &a.TipoEntrada, &a.Tarea, &a.Motivo, &a.ImporteMinor,
			&a.Moneda); err != nil {
			return nil, err
		}
		salida = append(salida, a)
	}
	return salida, filas.Err()
}

// ResumenSemana cuenta lo de los ultimos siete dias para la cabecera.
func (r *RepoBoveda) ResumenSemana(ctx context.Context, ownerID string) (signIns, pagos, retenidos int, err error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	err = r.pool.QueryRow(ctx, `
		select
			count(*) filter (where accion = 'sign_in'),
			count(*) filter (where accion = 'card'),
			count(*) filter (where accion = 'held')
		from boveda_actividad
		where owner_id = $1 and momento > now() - interval '7 days'`, ownerID).
		Scan(&signIns, &pagos, &retenidos)
	return
}

// Sesiones lista las sesiones abiertas.
func (r *RepoBoveda) Sesiones(ctx context.Context, ownerID string) ([]SesionBoveda, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select id, uuid::text, origen, etiqueta, abierta, ultima
		from boveda_sesiones
		where owner_id = $1
		order by ultima desc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []SesionBoveda{}
	for filas.Next() {
		var s SesionBoveda
		if err := filas.Scan(&s.ID, &s.UUID, &s.Origen, &s.Etiqueta, &s.Abierta, &s.Ultima); err != nil {
			return nil, err
		}
		salida = append(salida, s)
	}
	return salida, filas.Err()
}

// CerrarSesion borra una sesion del dueno.
func (r *RepoBoveda) CerrarSesion(ctx context.Context, ownerID, uuid string) (bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	tag, err := r.pool.Exec(ctx, `
		delete from boveda_sesiones where owner_id = $1 and uuid = $2`, ownerID, uuid)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// EsNoEncontrado dice si el error es "no hay fila".
func EsNoEncontrado(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
