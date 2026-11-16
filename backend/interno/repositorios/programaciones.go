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

	"ros/backend/interno/modelos"
)

// ErrProgramacionNoExiste la devuelve el update cuando no encontro la fila.
var ErrProgramacionNoExiste = errors.New("esa programacion no existe")

// ErrRevisionVieja la devuelve la edicion cuando alguien cambio la
// programacion mientras el llamador tenia una copia antigua.
var ErrRevisionVieja = errors.New("la programacion cambio mientras la editabas")

// columnasProgramacion es la lista unica: si se añade una columna se añade
// aqui y en escanearProgramacion, no en cinco consultas a la vez.
const columnasProgramacion = `id, owner_id, hilo_id, nombre, instruccion, cron, zona,
	run_at, tipo, estado, proxima, revision, saltos, ultima_ejecucion, creada, actualizada`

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
			(owner_id, hilo_id, nombre, instruccion, cron, zona, run_at, tipo, estado, proxima)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		returning id`,
		p.OwnerID, p.HiloID, p.Nombre, p.Instruccion, nuloSiVacio(p.Cron), p.Zona,
		p.RunAt, p.Tipo, p.Estado, p.Proxima).
		Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("crear programacion: %w", err)
	}
	return id, nil
}

// nuloSiVacio deja que una programacion de una sola vez guarde cron nulo en
// vez de una cadena vacia, que es lo que la restriccion de 0005 no permitia.
func nuloSiVacio(valor string) any {
	if valor == "" {
		return nil
	}
	return valor
}

// ProgramacionesDeHilo lista las programaciones de un hilo.
func (r *RepoAgente) ProgramacionesDeHilo(ctx context.Context, ownerID string, hiloID int64) ([]modelos.Programacion, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasProgramacion+`
		from programaciones
		where owner_id = $1 and hilo_id = $2 and estado <> 'terminada'
		order by proxima`, ownerID, hiloID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	return escanearProgramaciones(filas)
}

// TodasLasProgramaciones lista las programaciones del dueno.
func (r *RepoAgente) TodasLasProgramaciones(ctx context.Context, ownerID, estado string) ([]modelos.Programacion, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasProgramacion+`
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
		p, err := escanearProgramacion(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, p)
	}
	return salida, filas.Err()
}

// escanearProgramacion lee una fila. cron y run_at son nulos en las
// programaciones de una sola vez y en las de cron, respectivamente.
func escanearProgramacion(fila pgx.Row) (modelos.Programacion, error) {
	var p modelos.Programacion
	var cron *string
	err := fila.Scan(&p.ID, &p.OwnerID, &p.HiloID, &p.Nombre, &p.Instruccion,
		&cron, &p.Zona, &p.RunAt, &p.Tipo, &p.Estado, &p.Proxima, &p.Revision, &p.Saltos,
		&p.UltimaEjecucion, &p.Creada, &p.Actualizada)
	if cron != nil {
		p.Cron = *cron
	}
	return p, err
}

// ProgramacionPorID devuelve una programacion.
func (r *RepoAgente) ProgramacionPorID(ctx context.Context, id int64) (modelos.Programacion, error) {
	p, err := escanearProgramacion(r.pool.QueryRow(ctx, `
		select `+columnasProgramacion+`
		from programaciones where id = $1`, id))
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

// EdicionProgramacion son los campos que la pantalla puede cambiar. Nil es
// "no lo toques": el editor solo manda lo que cambio.
type EdicionProgramacion struct {
	Nombre      *string
	Instruccion *string
	Cron        *string
	Zona        *string
	/* RunAt solo se puede limpiar desde aqui: una vez es una fecha, no un
	   valor que se borre. nil = no tocar. */
	RunAt    *time.Time
	Tipo     *string
	Estado   *string
	Proxima  *time.Time
	Revision int64
}

// EditarProgramacion aplica una edicion parcial con revision optimista.
func (r *RepoAgente) EditarProgramacion(ctx context.Context, id int64, e EdicionProgramacion) error {
	tag, err := r.pool.Exec(ctx, `
		update programaciones
		set nombre      = coalesce($3, nombre),
		    instruccion = coalesce($4, instruccion),
		    cron        = case when $5::text is null then cron else nullif($5, '') end,
		    zona        = coalesce($6, zona),
		    run_at      = case when $7::timestamptz is null then run_at else $7 end,
		    tipo        = coalesce($8, tipo),
		    estado      = coalesce($9, estado),
		    proxima     = coalesce($10::timestamptz, proxima),
		    revision    = revision + 1,
		    actualizada = now()
		where id = $1 and revision = $2`,
		id, e.Revision, e.Nombre, e.Instruccion, e.Cron, e.Zona, e.RunAt, e.Tipo, e.Estado, e.Proxima)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrRevisionVieja
	}
	return nil
}

// BorrarProgramacion la elimina. Las ejecuciones caen por el on delete cascade.
func (r *RepoAgente) BorrarProgramacion(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `delete from programaciones where id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProgramacionNoExiste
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
		select `+columnasProgramacion+`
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

// RegistrarEjecucionManual apunta una ejecucion lanzada a mano.
//
// a diferencia de la del reloj, esta NO adelanta `proxima`: pulsar "ejecutar
// ahora" no debe cambiar cuando toca la siguiente, o el dueno perderia su
// horario por mirar la agenda.
//
// sourceID es el requestId de la pantalla: sirve para que reintentar tras un
// timeout devuelva el turno que ya existe en vez de lanzar otro.
func (r *RepoAgente) RegistrarEjecucionManual(ctx context.Context, ej modelos.EjecucionProgramacion, sourceID string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		insert into ejecuciones_programacion
			(programacion_id, turno_id, resultado, motivo, toca, manual, source_id)
		values ($1, $2, $3, $4, $5, true, $6)
		on conflict (programacion_id, source_id) where source_id <> '' do nothing`,
		ej.ProgramacionID, ej.TurnoID, ej.Resultado, ej.Motivo, ej.Toca, sourceID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	if _, err := tx.Exec(ctx, `
		update programaciones set ultima_ejecucion = $2, actualizada = now()
		where id = $1`, ej.ProgramacionID, ej.Toca); err != nil {
		return false, err
	}

	return true, tx.Commit(ctx)
}

// EjecucionManualPrevia devuelve el turno de un requestId ya lanzado.
func (r *RepoAgente) EjecucionManualPrevia(ctx context.Context, programacionID int64, sourceID string) (int64, bool, error) {
	var turnoID *int64
	err := r.pool.QueryRow(ctx, `
		select turno_id from ejecuciones_programacion
		where programacion_id = $1 and source_id = $2 and source_id <> ''`,
		programacionID, sourceID).Scan(&turnoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if turnoID == nil {
		return 0, true, nil
	}
	return *turnoID, true, nil
}

// TurnoActivoDe devuelve el turno que sigue vivo para una programacion, si lo
// hay: en cola, corriendo o esperando una respuesta del dueno.
func (r *RepoAgente) TurnoActivoDe(ctx context.Context, programacionID int64) (int64, string, bool, error) {
	var id int64
	var estado string
	err := r.pool.QueryRow(ctx, `
		select t.id, t.estado
		from ejecuciones_programacion e
		join turnos t on t.id = e.turno_id
		where e.programacion_id = $1 and t.estado in ('queued', 'running', 'esperando')
		order by e.creada desc
		limit 1`, programacionID).Scan(&id, &estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return id, estado, true, nil
}

// EjecucionesDe lista las ultimas ejecuciones de una programacion.
func (r *RepoAgente) EjecucionesDe(ctx context.Context, programacionID int64, limite int) ([]modelos.EjecucionProgramacion, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	// el estado del turno manda sobre el resultado apuntado: una ejecucion
	// recien encolada figura como "programada" para siempre si solo se mira
	// su fila, y la pantalla diria que sigue en cola cuando ya esta trabajando
	filas, err := r.pool.Query(ctx, `
		select e.id, e.programacion_id, e.turno_id, e.resultado, e.motivo, e.toca,
		       e.creada, coalesce(t.estado, '')
		from ejecuciones_programacion e
		left join turnos t on t.id = e.turno_id
		where e.programacion_id = $1
		order by e.creada desc
		limit $2`, programacionID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []modelos.EjecucionProgramacion{}
	for filas.Next() {
		var e modelos.EjecucionProgramacion
		if err := filas.Scan(&e.ID, &e.ProgramacionID, &e.TurnoID, &e.Resultado,
			&e.Motivo, &e.Toca, &e.Creada, &e.EstadoTurno); err != nil {
			return nil, err
		}
		salida = append(salida, e)
	}
	return salida, filas.Err()
}

// TurnoPorOrigen devuelve el turno ya encolado con ese source_id.
//
// existe por un caso real: si el proceso se cae entre encolar y apuntar la
// ejecucion, el reintento de la pantalla llega con el mismo requestId. el
// unique de turnos lo rechaza, y en vez de contestar "ya estaba en cola" se
// devuelve el turno que si existe, que es lo que el dueno espera.
func (r *RepoAgente) TurnoPorOrigen(ctx context.Context, hiloID int64, sourceID string) (int64, bool, error) {
	var id int64
	err := r.pool.QueryRow(ctx,
		`select id from turnos where hilo_id = $1 and source_id = $2`, hiloID, sourceID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}
