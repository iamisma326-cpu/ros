// programaciones: el agente despierta solo.
//
// el cron solo despierta; lo que se ejecuta es un turno normal. asi una
// programacion no tiene un camino distinto al de un mensaje, y todo lo que
// funciona en un turno funciona aqui.
package repositorios

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"crm-wa/backend/interno/modelos"
)

// ErrProgramacionNoExiste la devuelve el update cuando no encontro la fila.
var ErrProgramacionNoExiste = errors.New("esa programacion no existe")

// ErrRevisionVieja la devuelve la edicion cuando alguien cambio la
// programacion mientras el llamador tenia una copia antigua.
var ErrRevisionVieja = errors.New("la programacion cambio mientras la editabas")

// CrearProgramacion guarda una programacion nueva.
func (r *RepoAgente) CrearProgramacion(ctx context.Context, p modelos.Programacion) (int64, error) {
	if p.OwnerID == "" {
		p.OwnerID = "dueno"
	}
	if p.Tipo == "" {
		p.Tipo = modelos.TipoRepetida
	}
	if p.Estado == "" {
		p.Estado = modelos.ProgramacionActiva
	}

	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into programaciones
			(owner_id, hilo_id, nombre, instruccion, cron, zona, tipo, estado, proxima)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		returning id`,
		p.OwnerID, p.HiloID, p.Nombre, p.Instruccion, p.Cron, p.Zona, p.Tipo, p.Estado, p.Proxima).
		Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("crear programacion: %w", err)
	}
	return id, nil
}

// ProgramacionesDeHilo lista las programaciones de un hilo.
func (r *RepoAgente) ProgramacionesDeHilo(ctx context.Context, ownerID string, hiloID int64) ([]modelos.Programacion, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select id, owner_id, hilo_id, nombre, instruccion, cron, zona, tipo,
		       estado, proxima, revision, saltos, ultima_ejecucion, creada, actualizada
		from programaciones
		where owner_id = $1 and hilo_id = $2
		order by creada desc`, ownerID, hiloID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	return escanearProgramaciones(filas)
}

// TodasLasProgramaciones lista las de un dueno, opcionalmente por estado.
func (r *RepoAgente) TodasLasProgramaciones(ctx context.Context, ownerID, estado string) ([]modelos.Programacion, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select id, owner_id, hilo_id, nombre, instruccion, cron, zona, tipo,
		       estado, proxima, revision, saltos, ultima_ejecucion, creada, actualizada
		from programaciones
		where owner_id = $1 and ($2 = '' or estado = $2)
		order by creada desc`, ownerID, estado)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	return escanearProgramaciones(filas)
}

// escanearProgramaciones lee las filas de una consulta de programaciones.
func escanearProgramaciones(filas pgx.Rows) ([]modelos.Programacion, error) {
	salida := []modelos.Programacion{}
	for filas.Next() {
		var p modelos.Programacion
		if err := filas.Scan(&p.ID, &p.OwnerID, &p.HiloID, &p.Nombre, &p.Instruccion,
			&p.Cron, &p.Zona, &p.Tipo, &p.Estado, &p.Proxima, &p.Revision, &p.Saltos,
			&p.UltimaEjecucion, &p.Creada, &p.Actualizada); err != nil {
			return nil, err
		}
		salida = append(salida, p)
	}
	return salida, filas.Err()
}

// ProgramacionPorID devuelve una programacion.
func (r *RepoAgente) ProgramacionPorID(ctx context.Context, id int64) (modelos.Programacion, error) {
	var p modelos.Programacion
	err := r.pool.QueryRow(ctx, `
		select id, owner_id, hilo_id, nombre, instruccion, cron, zona, tipo,
		       estado, proxima, revision, saltos, ultima_ejecucion, creada, actualizada
		from programaciones where id = $1`, id).
		Scan(&p.ID, &p.OwnerID, &p.HiloID, &p.Nombre, &p.Instruccion, &p.Cron, &p.Zona,
			&p.Tipo, &p.Estado, &p.Proxima, &p.Revision, &p.Saltos, &p.UltimaEjecucion,
			&p.Creada, &p.Actualizada)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrProgramacionNoExiste
	}
	return p, err
}

// ActualizarProgramacion cambia cron, instruccion o zona.
//
// usa revision optimista: si dos turnos intentan cambiar la misma
// programacion, el segundo se entera en vez de pisar al primero.
func (r *RepoAgente) ActualizarProgramacion(ctx context.Context, id int64, revisionAntigua int64,
	instruccion, cron, zona string, proxima time.Time) error {

	tag, err := r.pool.Exec(ctx, `
		update programaciones
		set instruccion = coalesce(nullif($3, ''), instruccion),
		    cron        = coalesce(nullif($4, ''), cron),
		    zona        = coalesce(nullif($5, ''), zona),
		    proxima     = case when $4 = '' then proxima else $6 end,
		    revision    = revision + 1,
		    actualizada = now()
		where id = $1 and revision = $2`,
		id, revisionAntigua, instruccion, cron, zona, proxima)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrRevisionVieja
	}
	return nil
}

// PausarProgramacion la deja activa o pausada.
func (r *RepoAgente) PausarProgramacion(ctx context.Context, id int64, pausar bool) error {
	estado := modelos.ProgramacionActiva
	if pausar {
		estado = modelos.ProgramacionPausada
	}

	tag, err := r.pool.Exec(ctx, `
		update programaciones
		set estado = $2, revision = revision + 1, actualizada = now()
		where id = $1 and estado <> 'terminada'`, id, estado)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProgramacionNoExiste
	}
	return nil
}

// Vencidas devuelve las programaciones activas que ya tocan.
//
// no se reclaman aqui: el planificador se encarga de que no se pisen. esto
// solo dice cuales tocan.
func (r *RepoAgente) Vencidas(ctx context.Context, ahora time.Time, limite int) ([]modelos.Programacion, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select id, owner_id, hilo_id, nombre, instruccion, cron, zona, tipo,
		       estado, proxima, revision, saltos, ultima_ejecucion, creada, actualizada
		from programaciones
		where estado = 'activa' and proxima <= $1
		order by proxima
		limit $2`, ahora, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	return escanearProgramaciones(filas)
}

// RegistrarEjecucion apunta que una programacion desperto, y adelanta la
// proxima.
//
// el unique (programacion_id, toca) hace que dos procesos que despierten a la
// vez solo creen una fila: el segundo recibe un conflicto y no hace nada.
// devuelve false si ya estaba apuntada.
func (r *RepoAgente) RegistrarEjecucion(ctx context.Context, ej modelos.EjecucionProgramacion, proxima time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		insert into ejecuciones_programacion
			(programacion_id, turno_id, resultado, motivo, toca)
		values ($1, $2, $3, $4, $5)
		on conflict (programacion_id, toca) do nothing`,
		ej.ProgramacionID, ej.TurnoID, ej.Resultado, ej.Motivo, ej.Toca)
	if err != nil {
		return false, err
	}
	// ya lo apunto otro: no se vuelve a adelantar ni a crear turno
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	_, err = tx.Exec(ctx, `
		update programaciones
		set proxima = $2,
		    ultima_ejecucion = $3,
		    estado = case when tipo = 'una-vez' then 'terminada' else estado end,
		    actualizada = now()
		where id = $1`, ej.ProgramacionID, proxima, ej.Toca)
	if err != nil {
		return false, err
	}

	return true, tx.Commit(ctx)
}

// EjecucionesDe lista las ultimas ejecuciones de una programacion.
func (r *RepoAgente) EjecucionesDe(ctx context.Context, programacionID int64, limite int) ([]modelos.EjecucionProgramacion, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select id, programacion_id, turno_id, resultado, motivo, toca, creada
		from ejecuciones_programacion
		where programacion_id = $1
		order by creada desc
		limit $2`, programacionID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []modelos.EjecucionProgramacion{}
	for filas.Next() {
		var e modelos.EjecucionProgramacion
		if err := filas.Scan(&e.ID, &e.ProgramacionID, &e.TurnoID, &e.Resultado,
			&e.Motivo, &e.Toca, &e.Creada); err != nil {
			return nil, err
		}
		salida = append(salida, e)
	}
	return salida, filas.Err()
}
