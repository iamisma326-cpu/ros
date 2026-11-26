package repositorios

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

// ErrTareaNoExiste: la tarea no esta o no es de este dueno. Las dos cosas dan
// lo mismo a proposito: decir "existe pero no es tuya" filtra informacion.
var ErrTareaNoExiste = errors.New("la tarea no existe")

const columnasTarea = `id, owner_id, titulo, detalle, estado, origen,
	vence, cerrada, creada, actualizada, negocio_id, recordada, recurrencia,
	coalesce(chat_jid, '') as chat_jid`

func escanearTarea(fila interface {
	Scan(dest ...any) error
}) (modelos.Tarea, error) {
	var t modelos.Tarea
	err := fila.Scan(&t.ID, &t.OwnerID, &t.Titulo, &t.Detalle, &t.Estado, &t.Origen,
		&t.Vence, &t.Cerrada, &t.Creada, &t.Actualizada,
		&t.NegocioID, &t.Recordada, &t.Recurrencia, &t.ChatJID)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Tarea{}, ErrTareaNoExiste
	}
	return t, err
}

func (r *RepoAgente) CrearTarea(ctx context.Context, t modelos.Tarea) (modelos.Tarea, error) {
	recurrencia := t.Recurrencia
	if recurrencia == "" {
		recurrencia = modelos.RecurrenciaNinguna
	}
	fila := r.pool.QueryRow(ctx, `
		insert into tareas (owner_id, titulo, detalle, estado, origen, vence, negocio_id, recurrencia, chat_jid)
		values ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, ''))
		returning `+columnasTarea,
		t.OwnerID, t.Titulo, t.Detalle, t.Estado, t.Origen, t.Vence, t.NegocioID, recurrencia, t.ChatJID)
	return escanearTarea(fila)
}

// CambiarTarea guarda la tarea tal como queda. El repo escribe lo que le dan:
// quien decide que significa "no lo toques" es el servicio, que ya leyo la
// tarea. Mezclar las dos responsabilidades aqui es como aparecen los campos que
// se borran solos.
//
// Una tarea hecha o cancelada no se edita por aqui: el where la deja fuera y el
// llamador se entera porque no hay filas.
func (r *RepoAgente) CambiarTarea(ctx context.Context, ownerID string, id int64,
	titulo, detalle string, vence *time.Time, recurrencia string) (modelos.Tarea, error) {
	fila := r.pool.QueryRow(ctx, `
		update tareas
		set titulo = $3, detalle = $4, vence = $5, recurrencia = $6,
		    -- si la fecha nueva es futura, la tarea deja de estar vencida y
		    -- puede volver a avisarse el dia que toque
		    recordada = case when $5 is not null and $5 > now() then null else recordada end,
		    actualizada = now()
		where id = $2 and owner_id = $1 and estado in ('pendiente', 'en-curso')
		returning `+columnasTarea,
		ownerID, id, titulo, detalle, vence, recurrencia)
	return escanearTarea(fila)
}

// TareasDeContacto son las tareas abiertas de una conversacion. El limite y el
// orden son los mismos que en la ficha del negocio.
func (r *RepoAgente) TareasDeContacto(ctx context.Context, ownerID, chatJID string,
	soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasTarea+`
		from tareas
		where owner_id = $1 and chat_jid = $2
		  and (not $3 or estado in ('pendiente', 'en-curso'))
		order by (estado in ('pendiente', 'en-curso')) desc, vence nulls last, id desc
		limit $4`,
		ownerID, chatJID, soloAbiertas, limite)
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

// TareasDeNegocio devuelve las tareas de un negocio, abiertas primero y luego
// por fecha. El limite se queda en el repo porque la ficha no necesita un
// historial infinito y una tarea vieja sin cerrar no debe empujar fuera a la
// que vence hoy.
func (r *RepoAgente) TareasDeNegocio(ctx context.Context, ownerID string, negocioID int64,
	soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasTarea+`
		from tareas
		where owner_id = $1 and negocio_id = $2
		  and (not $3 or estado in ('pendiente', 'en-curso'))
		order by (estado in ('pendiente', 'en-curso')) desc, vence nulls last, id desc
		limit $4`,
		ownerID, negocioID, soloAbiertas, limite)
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

// TareasPorRecordar son las que ya vencieron y todavia no se avisaron.
//
// El corte es `vence < ahora`: una tarea que vence hoy a las 18:00 no esta
// vencida a las 9:00, y avisar antes de tiempo ensena a ignorar el aviso.
func (r *RepoAgente) TareasPorRecordar(ctx context.Context, ahora time.Time, limite int) ([]modelos.Tarea, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasTarea+`
		from tareas
		where recordada is null
		  and estado in ('pendiente', 'en-curso')
		  and vence is not null and vence < $1
		order by vence
		limit $2`,
		ahora, limite)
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

func (r *RepoAgente) MarcarTareaRecordada(ctx context.Context, id int64, cuando time.Time) error {
	_, err := r.pool.Exec(ctx,
		`update tareas set recordada = $2 where id = $1 and recordada is null`, id, cuando)
	return err
}

// RodarTarea deja una tarea recurrente lista para la proxima vez en vez de
// cerrarla: mismo titulo, nueva fecha, sin marca de aviso.
func (r *RepoAgente) RodarTarea(ctx context.Context, ownerID string, id int64, vence time.Time) (modelos.Tarea, error) {
	fila := r.pool.QueryRow(ctx, `
		update tareas
		set vence = $3, recordada = null, estado = 'pendiente', actualizada = now()
		where id = $2 and owner_id = $1
		returning `+columnasTarea,
		ownerID, id, vence)
	return escanearTarea(fila)
}

// ListarTareas devuelve las tareas del dueño sin filtros, para los que solo
// quieren la lista abierta.
func (r *RepoAgente) ListarTareas(ctx context.Context, ownerID, estado string, soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	return r.ListarTareasFiltradas(ctx, ownerID, FiltroTareas{
		Estado: estado, SoloAbiertas: soloAbiertas, Limite: limite,
	})
}

// FiltroTareas son los filtros de la agenda: por estado, por negocio y por
// cuando vence. Vacío o desconocido = no filtra.
type FiltroTareas struct {
	Estado       string
	SoloAbiertas bool
	Negocios     []int64
	Vencimiento  string
	Limite       int
}

// ListarTareasFiltradas devuelve las tareas del dueño con los filtros de la
// agenda: estado, negocio y vencimiento. Los negocios van en lista para poder
// elegir más de uno.
func (r *RepoAgente) ListarTareasFiltradas(ctx context.Context, ownerID string, filtro FiltroTareas) ([]modelos.Tarea, error) {
	limite := filtro.Limite
	if limite <= 0 || limite > 500 {
		limite = 20
	}

	condiciones := []string{"owner_id = $1"}
	args := []any{ownerID}
	poner := func(sql string, valor any) {
		args = append(args, valor)
		condiciones = append(condiciones, fmt.Sprintf(sql, len(args)))
	}
	if filtro.Estado != "" {
		poner("estado = $%d", filtro.Estado)
	}
	if filtro.SoloAbiertas {
		condiciones = append(condiciones, "estado in ('pendiente', 'en-curso')")
	}
	if len(filtro.Negocios) > 0 {
		marcas := make([]string, 0, len(filtro.Negocios))
		for _, id := range filtro.Negocios {
			args = append(args, id)
			marcas = append(marcas, fmt.Sprintf("$%d", len(args)))
		}
		condiciones = append(condiciones, "negocio_id in ("+strings.Join(marcas, ",")+")")
	}
	switch filtro.Vencimiento {
	case "vencidas":
		condiciones = append(condiciones, "vence is not null and vence < now()")
	case "hoy":
		poner("vence >= $%d", inicioDelDia(time.Now()))
		poner("vence < $%d", inicioDelDia(time.Now().AddDate(0, 0, 1)))
	case "manana":
		poner("vence >= $%d", inicioDelDia(time.Now().AddDate(0, 0, 1)))
		poner("vence < $%d", inicioDelDia(time.Now().AddDate(0, 0, 2)))
	case "semana":
		poner("vence >= $%d", inicioDelDia(time.Now()))
		poner("vence < $%d", inicioDelDia(time.Now().AddDate(0, 0, 7)))
	case "sin_fecha":
		condiciones = append(condiciones, "vence is null")
	}

	sql := `select ` + columnasTarea + `
		from tareas
		where ` + strings.Join(condiciones, " and ") + `
		order by (estado in ('pendiente', 'en-curso')) desc, vence nulls last, actualizada desc
		limit $` + strconv.Itoa(len(args)+1)
	args = append(args, limite)
	filas, err := r.pool.Query(ctx, sql, args...)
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

func (r *RepoAgente) CambiarEstadoTarea(ctx context.Context, ownerID string, id int64, estado string) (modelos.Tarea, error) {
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

func (r *RepoAgente) TareaPorID(ctx context.Context, ownerID string, id int64) (modelos.Tarea, error) {
	fila := r.pool.QueryRow(ctx,
		`select `+columnasTarea+` from tareas where id = $2 and owner_id = $1`,
		ownerID, id)
	return escanearTarea(fila)
}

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

// inicioDelDia devuelve el primer instante del día en la zona horaria del
// servidor: los filtros de «hoy» y «mañana» tienen que caer en el día que la
// persona ve, no en el del UTC.
func inicioDelDia(momento time.Time) time.Time {
	anio, mes, dia := momento.Date()
	return time.Date(anio, mes, dia, 0, 0, 0, 0, momento.Location())
}
