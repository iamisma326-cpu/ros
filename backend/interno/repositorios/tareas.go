// repositorio de tareas y de observaciones de una programacion (fase 6.9).
//
// dos cosas que parecen la misma tabla pero no lo son: una tarea es trabajo
// que queda por hacer, y una observacion es un valor que se vio en un
// momento. mezclarlas llenaria la lista de tareas de datos que nadie va a
// cerrar nunca.
package repositorios

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"crm-wa/backend/interno/modelos"
)

// columnasTarea es una sola lista para que el select y el returning no se
// desincronicen, que es el fallo clasico al añadir una columna.
const columnasTarea = `id, owner_id, titulo, detalle, estado, origen,
	vence, cerrada, creada, actualizada`

func escanearTarea(fila interface {
	Scan(dest ...any) error
}) (modelos.Tarea, error) {
	var t modelos.Tarea
	err := fila.Scan(&t.ID, &t.OwnerID, &t.Titulo, &t.Detalle, &t.Estado, &t.Origen,
		&t.Vence, &t.Cerrada, &t.Creada, &t.Actualizada)
	return t, err
}

// CrearTarea apunta trabajo pendiente.
func (r *RepoAgente) CrearTarea(ctx context.Context, t modelos.Tarea) (modelos.Tarea, error) {
	fila := r.pool.QueryRow(ctx, `
		insert into tareas (owner_id, titulo, detalle, estado, origen, vence)
		values ($1, $2, $3, $4, $5, $6)
		returning `+columnasTarea,
		t.OwnerID, t.Titulo, t.Detalle, t.Estado, t.Origen, t.Vence)
	return escanearTarea(fila)
}

// ListarTareas devuelve las tareas de un dueño, con filtros opcionales.
//
// abiertas es lo que de verdad se consulta: una lista que incluye lo ya hecho
// crece hasta que nadie la lee.
func (r *RepoAgente) ListarTareas(ctx context.Context, ownerID, estado string, soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}

	// status y abiertas son excluyentes: pedir "hecha" y "solo abiertas" a la
	// vez no devuelve nada, y el modelo lo leeria como "no hay nada"
	sql := `select ` + columnasTarea + `
		from tareas
		where owner_id = $1
		  and ($2 = '' or estado = $2)
		  and (not $3 or estado in ('pendiente', 'en-curso'))
		order by (estado in ('pendiente', 'en-curso')) desc, vence nulls last, actualizada desc
		limit $4`

	filas, err := r.pool.Query(ctx, sql, ownerID, estado, soloAbiertas, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []modelos.Tarea
	for filas.Next() {
		t, err := escanearTarea(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, t)
	}
	return salida, filas.Err()
}

// CambiarEstadoTarea mueve una tarea de estado.
//
// devuelve la tarea resultante para que el agente confirme leyendo lo que de
// verdad quedo guardado, no lo que creyo mandar.
func (r *RepoAgente) CambiarEstadoTarea(ctx context.Context, ownerID string, id int64, estado string) (modelos.Tarea, error) {
	// cerrada solo se rellena al terminar: una tarea que vuelve a pendiente
	// no puede arrastrar la fecha de cierre
	fila := r.pool.QueryRow(ctx, `
		update tareas
		set estado = $3,
		    cerrada = case when $3 in ('hecha', 'cancelada') then now() else null end,
		    actualizada = now()
		where id = $2 and owner_id = $1
		returning `+columnasTarea,
		ownerID, id, estado)
	return escanearTarea(fila)
}

// TareaPorID lee una tarea concreta del dueño.
func (r *RepoAgente) TareaPorID(ctx context.Context, ownerID string, id int64) (modelos.Tarea, error) {
	fila := r.pool.QueryRow(ctx,
		`select `+columnasTarea+` from tareas where id = $2 and owner_id = $1`,
		ownerID, id)
	return escanearTarea(fila)
}

// GuardarObservacion apunta lo que una programacion acaba de ver.
func (r *RepoAgente) GuardarObservacion(ctx context.Context, o modelos.ObservacionProgramacion) (int64, error) {
	observada := o.Observada
	if observada.IsZero() {
		observada = time.Now()
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into observaciones_programacion (programacion_id, clave, valor, nota, observada)
		values ($1, $2, $3, $4, $5)
		returning id`,
		o.ProgramacionID, o.Clave, o.Valor, o.Nota, observada).Scan(&id)
	return id, err
}

// UltimaObservacion devuelve el valor anterior de una clave.
//
// "no hay" no es un error: la primera ejecucion de una vigilancia no tiene con
// que comparar, y eso no es un fallo.
func (r *RepoAgente) UltimaObservacion(ctx context.Context, programacionID int64, clave string) (modelos.ObservacionProgramacion, bool, error) {
	var o modelos.ObservacionProgramacion
	err := r.pool.QueryRow(ctx, `
		select id, programacion_id, clave, valor, nota, observada, creada
		from observaciones_programacion
		where programacion_id = $1 and clave = $2
		order by observada desc, id desc
		limit 1`,
		programacionID, clave).
		Scan(&o.ID, &o.ProgramacionID, &o.Clave, &o.Valor, &o.Nota, &o.Observada, &o.Creada)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return modelos.ObservacionProgramacion{}, false, nil
		}
		return modelos.ObservacionProgramacion{}, false, fmt.Errorf("no pude leer la observacion anterior: %w", err)
	}
	return o, true, nil
}

// ObservacionesDeProgramacion devuelve la ultima de cada clave, para que una
// ejecucion sepa en una sola consulta como estaban todas sus referencias.
func (r *RepoAgente) ObservacionesDeProgramacion(ctx context.Context, programacionID int64) ([]modelos.ObservacionProgramacion, error) {
	filas, err := r.pool.Query(ctx, `
		select distinct on (clave) id, programacion_id, clave, valor, nota, observada, creada
		from observaciones_programacion
		where programacion_id = $1
		order by clave, observada desc, id desc`,
		programacionID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []modelos.ObservacionProgramacion
	for filas.Next() {
		var o modelos.ObservacionProgramacion
		if err := filas.Scan(&o.ID, &o.ProgramacionID, &o.Clave, &o.Valor,
			&o.Nota, &o.Observada, &o.Creada); err != nil {
			return nil, err
		}
		salida = append(salida, o)
	}
	return salida, filas.Err()
}
