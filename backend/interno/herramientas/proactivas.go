package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// Tareas es la libreta del agente tal como la ve una herramienta.
//
// Es el servicio y no el repositorio porque la herramienta NO debe poder cerrar
// una tarea recurrente: cerrarla mataria la repeticion en silencio, y el dueno
// solo lo notaria el dia que esperaba el recordatorio que nunca llego. Terminar
// pasa por el servicio, que sabe que una tarea que se repite se ria en vez de
// cerrarse.
type Tareas interface {
	Crear(ctx context.Context, entrada servicios.NuevaTarea) (modelos.Tarea, error)
	Listar(ctx context.Context, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	DelNegocio(ctx context.Context, negocio string, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	Terminar(ctx context.Context, id int64, autor string) (modelos.Tarea, error)
	Cancelar(ctx context.Context, id int64) (modelos.Tarea, error)
}

type Observaciones interface {
	GuardarObservacion(ctx context.Context, o modelos.ObservacionProgramacion) (int64, error)
	UltimaObservacion(ctx context.Context, programacionID int64, clave string) (modelos.ObservacionProgramacion, bool, error)
	ObservacionesDeProgramacion(ctx context.Context, programacionID int64) ([]modelos.ObservacionProgramacion, error)
}

func RegistrarProactivas(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaLeerFuente(ctx))
	r.Registrar(herramientaTarea(ctx))
	r.Registrar(herramientaProblema(ctx))
	r.Registrar(herramientaObservacion(ctx))
}

const maximoFuente = 24 << 10

func herramientaLeerFuente(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "read_source",
		Descripcion: "Lee el código de este CRM cuando el dueño pregunte cómo funciona algo. " +
			"Sin ruta, lista qué archivos hay.",
		Esquema: objeto(map[string]any{
			"ruta":  texto("ruta relativa dentro del código, ej: interno/servicios/agente.go. Vacío lista los archivos."),
			"linea": numero("línea por la que empezar, para leer un archivo largo por partes"),
		}),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Ruta  string `json:"ruta"`
				Linea int    `json:"linea"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				in = struct {
					Ruta  string `json:"ruta"`
					Linea int    `json:"linea"`
				}{}
			}

			base := ctx.DirectorioFuente
			if base == "" {
				return "", errors.New("no tengo acceso a mi propio código en este turno")
			}

			if strings.TrimSpace(in.Ruta) == "" {
				return listarFuentes(base)
			}
			return leerFuente(base, in.Ruta, in.Linea)
		},
	}
}

func listarFuentes(base string) (string, error) {
	var rutas []string
	err := filepath.WalkDir(base, func(ruta string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "vendor" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(ruta, ".go") {
			return nil
		}
		rel, err := filepath.Rel(base, ruta)
		if err != nil {
			return nil
		}
		rutas = append(rutas, rel)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("no pude listar el código: %w", err)
	}
	if len(rutas) == 0 {
		return "no hay archivos de código en la ruta configurada", nil
	}
	sort.Strings(rutas)

	var b strings.Builder
	b.WriteString("Archivos de este CRM:\n")
	for _, r := range rutas {
		fmt.Fprintf(&b, "- %s\n", r)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func leerFuente(base, ruta string, desde int) (string, error) {
	limpia, err := rutaSegura(base, ruta)
	if err != nil {
		return "", err
	}

	f, err := os.Open(limpia)
	if err != nil {
		return "", fmt.Errorf("no encontré %q", ruta)
	}
	defer f.Close()

	if desde < 1 {
		desde = 1
	}

	var b strings.Builder
	buf := make([]byte, maximoFuente)
	n, err := f.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("no pude leer %q: %w", ruta, err)
	}

	lineas := strings.Split(string(buf[:n]), "\n")
	for i, linea := range lineas {
		num := i + 1
		if num < desde {
			continue
		}
		fmt.Fprintf(&b, "%d| %s\n", num, linea)
	}

	salida := b.String()
	if n == maximoFuente {
		salida += "\n(archivo cortado: pide otra parte con el argumento linea)"
	}
	return strings.TrimRight(salida, "\n"), nil
}

func rutaSegura(base, ruta string) (string, error) {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(filepath.Join(base, filepath.FromSlash(strings.TrimSpace(ruta))))
	if err != nil {
		return "", err
	}
	if abs != absBase && !strings.HasPrefix(abs, absBase+string(os.PathSeparator)) {
		return "", fmt.Errorf("%q está fuera del código del proyecto", ruta)
	}
	if _, err := os.Stat(abs); err != nil {
		return "", fmt.Errorf("no encontré %q", ruta)
	}
	return abs, nil
}

// explicarErrorDeTarea traduce el error del servicio a algo que el modelo pueda
// usar: decirle "no se pudo" lo deja reintentando lo mismo.
func explicarErrorDeTarea(err error) error {
	switch {
	case errors.Is(err, servicios.ErrTareaSinTitulo):
		return errors.New("la tarea necesita un título")
	case errors.Is(err, servicios.ErrTareaNoExiste):
		return errors.New("esa tarea no existe; míralas con la acción listar")
	case errors.Is(err, servicios.ErrTareaCerrada):
		return errors.New("esa tarea ya está cerrada")
	case errors.Is(err, servicios.ErrRecurrenciaInvalida):
		return errors.New("la recurrencia tiene que ser ninguna, diaria, semanal o mensual")
	default:
		return err
	}
}

func herramientaTarea(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "task",
		Descripcion: "Apunta o retoma trabajo en curso. Úsala para no perder un encargo de varias vueltas " +
			"y para ver qué quedó pendiente.",
		Esquema: objeto(map[string]any{
			"accion":      texto("listar | crear | empezar | terminar | cancelar"),
			"id":          numero("id de la tarea, para empezar, terminar o cancelar"),
			"titulo":      texto("título corto, al crear"),
			"detalle":     texto("qué hay que hacer, al crear"),
			"vence":       texto("fecha límite AAAA-MM-DD, si la hay"),
			"recurrencia": texto("ninguna | diaria | semanal | mensual. Sólo con fecha: sin fecha no hay cuándo repetirla"),
			"negocio":     texto("uuid del negocio del CRM al que pertenece, al crear o al listar"),
			"abiertas":    booleano("al listar: true para ver sólo lo que queda vivo"),
		}, "accion"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Accion      string `json:"accion"`
				ID          any    `json:"id"`
				Titulo      string `json:"titulo"`
				Detalle     string `json:"detalle"`
				Vence       string `json:"vence"`
				Recurrencia string `json:"recurrencia"`
				Negocio     string `json:"negocio"`
				Abiertas    bool   `json:"abiertas"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if ctx.Tareas == nil {
				return "", errors.New("no hay tareas configuradas en este turno")
			}

			switch strings.ToLower(strings.TrimSpace(in.Accion)) {
			case "listar", "":
				return listarTareas(c, ctx, in.Abiertas, in.Negocio)

			case "crear":
				if strings.TrimSpace(in.Titulo) == "" {
					return "", errors.New("falta el título")
				}
				var vence *time.Time
				if strings.TrimSpace(in.Vence) != "" {
					fecha, err := parsearFecha(in.Vence)
					if err != nil {
						return "", err
					}
					vence = fecha
				}
				creada, err := ctx.Tareas.Crear(c, servicios.NuevaTarea{
					Titulo:      in.Titulo,
					Detalle:     in.Detalle,
					Vence:       vence,
					Recurrencia: in.Recurrencia,
					NegocioUUID: in.Negocio,
					Origen:      modelos.TareaManual,
				})
				if err != nil {
					return "", explicarErrorDeTarea(err)
				}
				return "tarea #" + fmt.Sprint(creada.ID) + " apuntada: " + lineaTarea(creada), nil

			case "terminar", "cancelar":
				id, err := parsearID(in.ID)
				if err != nil {
					return "", err
				}
				var cambiada modelos.Tarea
				if strings.ToLower(strings.TrimSpace(in.Accion)) == "terminar" {
					cambiada, err = ctx.Tareas.Terminar(c, id, "agente")
				} else {
					cambiada, err = ctx.Tareas.Cancelar(c, id)
				}
				if err != nil {
					return "", explicarErrorDeTarea(err)
				}
				if cambiada.Estado == modelos.TareaPendiente {
					// se repite: sigue abierta con la fecha nueva
					return "tarea #" + fmt.Sprint(cambiada.ID) + " hecha; se repite y ya quedo para el " +
						cambiada.Vence.Format("2006-01-02"), nil
				}
				return lineaTarea(cambiada), nil

			default:
				return "", fmt.Errorf("%q no es una acción: usa listar, crear, terminar o cancelar", in.Accion)
			}
		},
	}
}

func listarTareas(c context.Context, ctx *Contexto, abiertas bool, negocio string) (string, error) {
	var (
		ts  []modelos.Tarea
		err error
	)
	if strings.TrimSpace(negocio) != "" {
		ts, err = ctx.Tareas.DelNegocio(c, negocio, abiertas, 50)
		if err != nil {
			// un uuid que no es un negocio es el error mas probable aqui: se dice
			// tal cual en vez de devolver "no hay tareas", que haria pensar que
			// el negocio existe y esta vacio
			return "", explicarErrorDeTarea(err)
		}
	} else {
		ts, err = ctx.Tareas.Listar(c, abiertas, 20)
		if err != nil {
			return "", err
		}
	}
	if len(ts) == 0 {
		if abiertas {
			return "no hay tareas abiertas", nil
		}
		return "no hay ninguna tarea apuntada", nil
	}
	var b strings.Builder
	for _, t := range ts {
		b.WriteString(lineaTarea(t))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func lineaTarea(t modelos.Tarea) string {
	extra := ""
	if t.Vence != nil {
		extra = ", vence " + t.Vence.Format("2006-01-02")
	}
	if t.Recurrencia != "" && t.Recurrencia != modelos.RecurrenciaNinguna {
		extra += ", se repite " + t.Recurrencia
	}
	if t.Origen != modelos.TareaManual && t.Origen != "" {
		extra += ", la abrí yo"
	}
	return fmt.Sprintf("#%d [%s] %s%s", t.ID, t.Estado, t.Titulo, extra)
}

func herramientaProblema(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "proactive_issue",
		Descripcion: "Abre un problema que detectaste sin que te lo pidieran, para que no se pierda. " +
			"Es para algo que impide o empeora el trabajo del dueño, no para comentarios.",
		Esquema: objeto(map[string]any{
			"titulo":   texto("el problema en una frase, sin dramatismo"),
			"detalle":  texto("qué lo evidencia y qué haría falta para arreglarlo"),
			"gravedad": texto("baja | media | alta, según lo que impide"),
		}, "titulo", "detalle"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Titulo   string `json:"titulo"`
				Detalle  string `json:"detalle"`
				Gravedad string `json:"gravedad"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if strings.TrimSpace(in.Titulo) == "" {
				return "", errors.New("falta el título")
			}
			if strings.TrimSpace(in.Detalle) == "" {
				return "", errors.New("un problema sin detalle no se puede arreglar después: falta el detalle")
			}
			if ctx.Tareas == nil {
				return "", errors.New("no hay dónde apuntar problemas en este turno")
			}

			gravedad := strings.ToLower(strings.TrimSpace(in.Gravedad))
			switch gravedad {
			case "":
				gravedad = "media"
			case "baja", "media", "alta":
			default:
				return "", fmt.Errorf("%q no es una gravedad: usa baja, media o alta", in.Gravedad)
			}

			t, err := ctx.Tareas.Crear(c, servicios.NuevaTarea{
				Titulo:  "[problema] " + strings.TrimSpace(in.Titulo),
				Detalle: "gravedad: " + gravedad + "\n" + in.Detalle,
				Origen:  modelos.TareaProactiva,
			})
			if err != nil {
				return "", fmt.Errorf("no pude abrir el problema: %w", err)
			}
			return fmt.Sprintf("problema #%d abierto (%s)", t.ID, gravedad), nil
		},
	}
}

func herramientaObservacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "schedule_record_observation",
		Descripcion: "Guarda el valor que acabas de ver en una programación, para poder compararlo la próxima vez. " +
			"Sin esto una vigilancia no distingue un cambio de una primera mirada.",
		Esquema: objeto(map[string]any{
			"programacion_id": numero("id de la programación, el que da schedule_list"),
			"clave":           texto("nombre corto y estable de lo vigilado, ej: ultimo_mensaje o precio"),
			"valor":           texto("lo observado, en texto comparable"),
			"nota":            texto("contexto útil: de dónde salió y qué significa"),
			"comparar":        booleano("true para que te devuelva el valor anterior y si cambió"),
		}, "programacion_id", "clave", "valor"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				ProgramacionID any    `json:"programacion_id"`
				Clave          string `json:"clave"`
				Valor          string `json:"valor"`
				Nota           string `json:"nota"`
				Comparar       bool   `json:"comparar"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if ctx.Observaciones == nil {
				return "", errors.New("no hay observaciones configuradas en este turno")
			}

			id, err := parsearID(in.ProgramacionID)
			if err != nil {
				return "", errors.New("falta el id de la programación")
			}
			clave := strings.TrimSpace(in.Clave)
			if clave == "" {
				return "", errors.New("falta la clave")
			}
			if len(clave) > 80 {
				return "", errors.New("la clave pasa de 80 caracteres: usa algo corto y estable")
			}

			var anterior modelos.ObservacionProgramacion
			var habia bool
			if in.Comparar {
				anterior, habia, err = ctx.Observaciones.UltimaObservacion(c, id, clave)
				if err != nil {
					return "", err
				}
			}

			_, err = ctx.Observaciones.GuardarObservacion(c, modelos.ObservacionProgramacion{
				ProgramacionID: id,
				Clave:          clave,
				Valor:          in.Valor,
				Nota:           in.Nota,
			})
			if err != nil {
				return "", fmt.Errorf("no pude guardar la observación: %w", err)
			}

			switch {
			case !in.Comparar:
				return "observación guardada", nil
			case !habia:
				return "observación guardada; no había un valor anterior con el que comparar", nil
			case anterior.Valor == in.Valor:
				return fmt.Sprintf("observación guardada; sin cambios desde %s",
					anterior.Observada.Format("2006-01-02 15:04")), nil
			default:
				return fmt.Sprintf("observación guardada; CAMBIÓ: antes %q (%s), ahora %q",
					anterior.Valor, anterior.Observada.Format("2006-01-02 15:04"), in.Valor), nil
			}
		},
	}
}
