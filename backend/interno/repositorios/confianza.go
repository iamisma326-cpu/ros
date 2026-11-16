// repositorio de confianza: el registro de lo que hizo el agente y lo que costó.
//
// no es una tabla nueva: los turnos y sus eventos ya son ese registro. lo que
// faltaba era leerlos con la forma que pide la pantalla de uso.
package repositorios

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TurnoConCosto es un turno con lo necesario para pintar una entrada.
type TurnoConCosto struct {
	ID          int64
	HiloID      int64
	Origen      string
	Canal       string
	Autor       string
	Estado      string
	Instruccion string
	Error       string
	CosteUSD    float64
	Creado      time.Time
	Terminado   *time.Time
}

// EventoDeTurno es una línea del registro de un turno.
type EventoDeTurno struct {
	TurnoID     int64
	Tipo        string
	Herramienta string
	Contenido   string
	Creado      time.Time
}

type RepoConfianza struct {
	pool *pgxpool.Pool
}

func NuevoRepoConfianza(pool *pgxpool.Pool) *RepoConfianza {
	return &RepoConfianza{pool: pool}
}

// Turnos devuelve los turnos del dueño, del más nuevo al más viejo.
//
// La paginación es por (creado, id) y no por offset: un turno nuevo mientras se
// pagina no debe duplicar ni saltarse filas.
func (r *RepoConfianza) Turnos(ctx context.Context, ownerID string, antesDe *time.Time, antesID int64, limite int) ([]TurnoConCosto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select t.id, t.hilo_id, t.origen, t.canal, t.autor, t.estado,
		       t.instruccion, t.error, t.coste_usd::float8, t.creado, t.terminado
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1
		  and ($2::timestamptz is null or (t.creado, t.id) < ($2::timestamptz, $3::bigint))
		order by t.creado desc, t.id desc
		limit $4`, ownerID, antesDe, antesID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []TurnoConCosto
	for filas.Next() {
		var t TurnoConCosto
		if err := filas.Scan(&t.ID, &t.HiloID, &t.Origen, &t.Canal, &t.Autor, &t.Estado,
			&t.Instruccion, &t.Error, &t.CosteUSD, &t.Creado, &t.Terminado); err != nil {
			return nil, err
		}
		lista = append(lista, t)
	}
	return lista, filas.Err()
}

// Eventos devuelve los eventos de varios turnos a la vez, en orden.
func (r *RepoConfianza) Eventos(ctx context.Context, turnoIDs []int64) (map[int64][]EventoDeTurno, error) {
	salida := map[int64][]EventoDeTurno{}
	if len(turnoIDs) == 0 {
		return salida, nil
	}
	filas, err := r.pool.Query(ctx, `
		select turno_id, tipo, herramienta, contenido, creado
		from eventos_turno
		where turno_id = any($1::bigint[])
		order by turno_id, id`, turnoIDs)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	for filas.Next() {
		var e EventoDeTurno
		if err := filas.Scan(&e.TurnoID, &e.Tipo, &e.Herramienta, &e.Contenido, &e.Creado); err != nil {
			return nil, err
		}
		salida[e.TurnoID] = append(salida[e.TurnoID], e)
	}
	return salida, filas.Err()
}

// GastoPorDia suma el coste de cada día desde una fecha.
func (r *RepoConfianza) GastoPorDia(ctx context.Context, ownerID string, desde time.Time) (map[string]float64, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select to_char(t.creado at time zone 'utc', 'YYYY-MM-DD') as dia,
		       sum(t.coste_usd)::float8
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1 and t.creado >= $2
		group by 1`, ownerID, desde)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := map[string]float64{}
	for filas.Next() {
		var dia string
		var total float64
		if err := filas.Scan(&dia, &total); err != nil {
			return nil, err
		}
		salida[dia] = total
	}
	return salida, filas.Err()
}

// Resumen suma lo del periodo: turnos, acciones y dinero.
func (r *RepoConfianza) Resumen(ctx context.Context, ownerID string, desde time.Time) (turnos, acciones int, coste float64, err error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	err = r.pool.QueryRow(ctx, `
		select count(*), coalesce(sum(t.coste_usd), 0)::float8
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1 and t.creado >= $2`, ownerID, desde).
		Scan(&turnos, &coste)
	if err != nil {
		return 0, 0, 0, err
	}
	err = r.pool.QueryRow(ctx, `
		select count(*)
		from eventos_turno e
		join turnos t on t.id = e.turno_id
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1 and t.creado >= $2 and e.tipo = 'herramienta'`, ownerID, desde).
		Scan(&acciones)
	return turnos, acciones, coste, err
}
