package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Las automatizaciones del dueño.

var ErrAutomatizacionNoExiste = errors.New("la automatización no existe")

type Automatizacion struct {
	ID         int64
	OwnerID    string
	Nombre     string
	Activo     bool
	Disparador string
	Palabras   []string
	Etiquetas  []string
	Desde      string
	Hasta      string
	Dias       []int
	Zona       string
	Accion     string
	Valor      string
	Veces      int
	UltimaVez  *time.Time
	Creado     time.Time
}

// CambioAutomatizacion son los campos que el dueño puede corregir de una
// regla ya creada. Los que llegan vacíos se dejan como estaban.
type CambioAutomatizacion struct {
	Nombre    string
	Palabras  []string
	Etiquetas []string
	Desde     string
	Hasta     string
	Dias      []int
	Accion    string
	Valor     string
}

type RepoAutomatizaciones struct{ pool *pgxpool.Pool }

func NuevoRepoAutomatizaciones(pool *pgxpool.Pool) *RepoAutomatizaciones {
	return &RepoAutomatizaciones{pool: pool}
}

const columnasAutomatizacion = `
  a.id, a.owner_id, a.nombre, a.activo, a.disparador, a.palabras, a.etiquetas,
  a.desde, a.hasta, a.dias, a.zona, a.accion, a.valor,
  a.veces, a.ultima_vez, a.creado`

func leerAutomatizacion(row pgx.Row) (Automatizacion, error) {
	var a Automatizacion
	err := row.Scan(&a.ID, &a.OwnerID, &a.Nombre, &a.Activo, &a.Disparador, &a.Palabras,
		&a.Etiquetas, &a.Desde, &a.Hasta, &a.Dias, &a.Zona,
		&a.Accion, &a.Valor, &a.Veces, &a.UltimaVez, &a.Creado)
	return a, err
}

func (r *RepoAutomatizaciones) Listar(ctx context.Context, ownerID string) ([]Automatizacion, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasAutomatizacion+` from automatizaciones a
		where a.owner_id = $1 order by a.creado desc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []Automatizacion
	for filas.Next() {
		a, err := leerAutomatizacion(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, a)
	}
	return lista, filas.Err()
}

// Activas son las que se evalúan al entrar un mensaje.
func (r *RepoAutomatizaciones) Activas(ctx context.Context, ownerID string) ([]Automatizacion, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasAutomatizacion+` from automatizaciones a
		where a.owner_id = $1 and a.activo order by a.id asc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []Automatizacion
	for filas.Next() {
		a, err := leerAutomatizacion(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, a)
	}
	return lista, filas.Err()
}

func (r *RepoAutomatizaciones) Crear(ctx context.Context, a Automatizacion) (Automatizacion, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into automatizaciones
		  (owner_id, nombre, activo, disparador, palabras, etiquetas, desde, hasta, dias, zona, accion, valor)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) returning id`,
		a.OwnerID, a.Nombre, a.Activo, a.Disparador, a.Palabras, a.Etiquetas,
		a.Desde, a.Hasta, a.Dias, a.Zona, a.Accion, a.Valor).Scan(&id)
	if err != nil {
		return Automatizacion{}, err
	}
	return r.PorID(ctx, a.OwnerID, id)
}

func (r *RepoAutomatizaciones) PorID(ctx context.Context, ownerID string, id int64) (Automatizacion, error) {
	a, err := leerAutomatizacion(r.pool.QueryRow(ctx, `
		select `+columnasAutomatizacion+` from automatizaciones a
		where a.id = $1 and a.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Automatizacion{}, ErrAutomatizacionNoExiste
	}
	return a, err
}

func (r *RepoAutomatizaciones) Borrar(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx,
		`delete from automatizaciones where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrAutomatizacionNoExiste
	}
	return nil
}

// Editar cambia lo que dice una regla. Los valores que llegan vacíos se
// dejan como estaban: el dueño puede cambiar solo el nombre, o solo las
// palabras, sin tener que reescribirlo todo.
func (r *RepoAutomatizaciones) Editar(ctx context.Context, ownerID string, id int64,
	cambio CambioAutomatizacion) error {

	res, err := r.pool.Exec(ctx, `
		update automatizaciones a set
		  nombre = case when $3 <> '' then $3 else a.nombre end,
		  palabras = case when $4 is not null then $4 else a.palabras end,
		  etiquetas = case when $5 is not null then $5 else a.etiquetas end,
		  desde = case when $6 <> '' then $6 else a.desde end,
		  hasta = case when $7 <> '' then $7 else a.hasta end,
		  dias = case when $8 is not null then $8 else a.dias end,
		  accion = case when $9 <> '' then $9 else a.accion end,
		  valor = case when $10 <> '' then $10 else a.valor end
		where a.id = $1 and a.owner_id = $2`,
		id, ownerID, cambio.Nombre, cambio.Palabras, cambio.Etiquetas,
		cambio.Desde, cambio.Hasta, cambio.Dias, cambio.Accion, cambio.Valor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrAutomatizacionNoExiste
	}
	return nil
}

func (r *RepoAutomatizaciones) CambiarActivo(ctx context.Context, ownerID string, id int64,
	activo bool) error {

	res, err := r.pool.Exec(ctx,
		`update automatizaciones set activo = $3 where id = $1 and owner_id = $2`,
		id, ownerID, activo)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrAutomatizacionNoExiste
	}
	return nil
}

// AnotarUso suma una vez y deja la fecha. Se guarda para que el dueño pueda
// ver qué automatización trabaja de verdad y cuál no se disparó nunca.
func (r *RepoAutomatizaciones) AnotarUso(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx,
		`update automatizaciones set veces = veces + 1, ultima_vez = now() where id = $1`, id)
	return err
}
