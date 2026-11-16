// las cuatro herramientas de programacion (fase 6.6).
//
// una programacion es una instruccion que el agente recibe cada cierto tiempo.
// el plan (§15.11) pide: cron de 5 campos, zona obligatoria, una-vez o
// repetida, y revision optimista para que dos ediciones no se pisen.
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
	"crm-wa/backend/interno/servicios"
)

// Programaciones es lo que las herramientas necesitan del almacen.
type Programaciones interface {
	CrearProgramacion(ctx context.Context, p modelos.Programacion) (int64, error)
	ProgramacionesDeHilo(ctx context.Context, ownerID string, hiloID int64) ([]modelos.Programacion, error)
	ProgramacionPorID(ctx context.Context, id int64) (modelos.Programacion, error)
	ActualizarProgramacion(ctx context.Context, id, revisionAntigua int64, instruccion, cron, zona string, proxima time.Time) error
	PausarProgramacion(ctx context.Context, id int64, pausar bool) error
}

// RegistrarProgramaciones añade las cuatro herramientas de la fase 6.6.
func RegistrarProgramaciones(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaListarProgramaciones(ctx))
	r.Registrar(herramientaCrearProgramacion(ctx))
	r.Registrar(herramientaEditarProgramacion(ctx))
	r.Registrar(herramientaPausarProgramacion(ctx))
}

// parsearID acepta el id como numero o como texto: los modelos menores mandan
// strings donde se espera un entero.
func parsearID(v any) (int64, error) {
	switch x := v.(type) {
	case float64:
		return int64(x), nil
	case string:
		if strings.TrimSpace(x) == "" {
			return 0, errors.New("falta el id")
		}
		var n int64
		if _, err := fmt.Sscanf(strings.TrimSpace(x), "%d", &n); err != nil {
			return 0, fmt.Errorf("id invalido: %q", x)
		}
		return n, nil
	}
	return 0, errors.New("falta el id")
}

// lineaProgramacion formatea una programacion para que la lea el modelo.
func lineaProgramacion(p modelos.Programacion) string {
	estado := p.Estado
	if p.Estado == modelos.ProgramacionActiva {
		estado = fmt.Sprintf("activa, próxima %s", p.Proxima.Format("2006-01-02 15:04"))
	}
	return fmt.Sprintf("#%d [%s] %q · cron %q (%s) · rev %d · %s",
		p.ID, p.Tipo, p.Nombre, p.Cron, p.Zona, p.Revision, estado)
}

// --- schedule_list ---

func herramientaListarProgramaciones(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "schedule_list",
		Descripcion: "Lista las programaciones de esta conversación.",
		Esquema:     objeto(map[string]any{}),
		Ejecutar: func(c context.Context, _ json.RawMessage) (string, error) {
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}
			if ctx.HiloID == 0 {
				return "", errors.New("este turno no está atado a un hilo")
			}

			ps, err := ctx.Programaciones.ProgramacionesDeHilo(c, ctx.owner(), ctx.HiloID)
			if err != nil {
				return "", err
			}
			if len(ps) == 0 {
				return "no hay ninguna programación en esta conversación", nil
			}

			var b strings.Builder
			for _, p := range ps {
				b.WriteString(lineaProgramacion(p))
				b.WriteString("\n")
			}
			return strings.TrimRight(b.String(), "\n"), nil
		},
	}
}

// --- schedule_create ---

func herramientaCrearProgramacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "schedule_create",
		Descripcion: "Crea una tarea que se repite o se hace una vez. " +
			"El cron tiene 5 campos: minuto hora día-del-mes mes día-de-la-semana.",
		Esquema: objeto(map[string]any{
			"nombre":      texto("nombre corto para reconocerla (ej: resumen matutino)"),
			"instruccion": texto("qué debe hacer el agente cada vez que despierte"),
			"cron":        texto("expresión cron de 5 campos, ej: \"0 8 * * *\" todos los días a las 8"),
			"zona":        texto("zona horaria IANA, ej: America/Lima"),
			"una_vez":     booleano("true si debe ejecutarse una sola vez"),
		}, "nombre", "instruccion", "cron", "zona"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Nombre      string `json:"nombre"`
				Instruccion string `json:"instruccion"`
				Cron        string `json:"cron"`
				Zona        string `json:"zona"`
				UnaVez      bool   `json:"una_vez"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if strings.TrimSpace(in.Nombre) == "" {
				return "", errors.New("falta el nombre")
			}
			if strings.TrimSpace(in.Instruccion) == "" {
				return "", errors.New("falta la instrucción")
			}
			// se valida antes de guardar: el error se ve aquí, no en un log
			// de madrugada
			if err := servicios.ValidarCron(in.Cron); err != nil {
				return "", err
			}
			if err := servicios.ValidarZona(in.Zona); err != nil {
				return "", err
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}
			if ctx.HiloID == 0 {
				return "", errors.New("este turno no está atado a un hilo")
			}

			proxima, err := servicios.ProximaToca(in.Cron, in.Zona, time.Now())
			if err != nil {
				return "", err
			}

			tipo := modelos.TipoRepetida
			if in.UnaVez {
				tipo = modelos.TipoUnaVez
			}

			id, err := ctx.Programaciones.CrearProgramacion(c, modelos.Programacion{
				OwnerID: ctx.owner(), HiloID: ctx.HiloID,
				Nombre: in.Nombre, Instruccion: in.Instruccion,
				Cron: in.Cron, Zona: in.Zona, Tipo: tipo, Proxima: proxima,
			})
			if err != nil {
				return "", err
			}

			return fmt.Sprintf("creada #%d %q; la próxima es %s",
				id, in.Nombre, proxima.Format("2006-01-02 15:04")), nil
		},
	}
}

// --- schedule_update ---

func herramientaEditarProgramacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "schedule_update",
		Descripcion: "Cambia la instrucción, el cron o la zona de una programación. " +
			"Pasa la revision actual que devolvió schedule_list.",
		Esquema: objeto(map[string]any{
			"id":          entero("id de la programación"),
			"revision":    entero("revisión actual; si no coincide, la edición se rechaza"),
			"instruccion": texto("instrucción nueva; vacío = no cambiar"),
			"cron":        texto("cron nuevo; vacío = no cambiar"),
			"zona":        texto("zona nueva; vacío = no cambiar"),
		}, "id", "revision"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				ID          any    `json:"id"`
				Revision    int64  `json:"revision"`
				Instruccion string `json:"instruccion"`
				Cron        string `json:"cron"`
				Zona        string `json:"zona"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			id, err := parsearID(in.ID)
			if err != nil {
				return "", err
			}
			if in.Cron != "" {
				if err := servicios.ValidarCron(in.Cron); err != nil {
					return "", err
				}
			}
			if in.Zona != "" {
				if err := servicios.ValidarZona(in.Zona); err != nil {
					return "", err
				}
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}

			// la proxima solo se recalcula si cambia el cron o la zona
			var proxima time.Time
			if in.Cron != "" {
				p, err := ctx.Programaciones.ProgramacionPorID(c, id)
				if err != nil {
					return "", err
				}
				zona := in.Zona
				if zona == "" {
					zona = p.Zona
				}
				proxima, err = servicios.ProximaToca(in.Cron, zona, time.Now())
				if err != nil {
					return "", err
				}
			}

			err = ctx.Programaciones.ActualizarProgramacion(c, id, in.Revision,
				in.Instruccion, in.Cron, in.Zona, proxima)
			if errors.Is(err, repositorios.ErrRevisionVieja) {
				return "la programación cambió mientras la editabas; vuelve a listarla", nil
			}
			if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
				return fmt.Sprintf("no existe la programación #%d", id), nil
			}
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("actualizada #%d", id), nil
		},
	}
}

// --- schedule_pause ---

func herramientaPausarProgramacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "schedule_pause",
		Descripcion: "Pausa o reanuda una programación. Pausada no despierta hasta que se reanude.",
		Esquema: objeto(map[string]any{
			"id":       entero("id de la programación"),
			"reanudar": booleano("true para reanudar; false u omitido para pausar"),
		}, "id"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				ID       any  `json:"id"`
				Reanudar bool `json:"reanudar"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			id, err := parsearID(in.ID)
			if err != nil {
				return "", err
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}

			err = ctx.Programaciones.PausarProgramacion(c, id, !in.Reanudar)
			if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
				return fmt.Sprintf("no existe la programación #%d", id), nil
			}
			if err != nil {
				return "", err
			}
			if in.Reanudar {
				return fmt.Sprintf("reanudada #%d", id), nil
			}
			return fmt.Sprintf("pausada #%d", id), nil
		},
	}
}
