// las cuatro herramientas de la fase 6.9: lo que el agente hace sin que se lo
// pidan.
//
// las tres primeras comparten una idea: el agente necesita memoria de trabajo
// (una tarea abierta), criterio para abrir algo solo (un problema) y acceso a
// lo que dice su propio codigo. la cuarta es la que hace util una vigilancia:
// guardar el valor que se vio la ultima vez para poder comparar.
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

	"crm-wa/backend/interno/modelos"
)

// Tareas es el almacen de trabajo pendiente.
type Tareas interface {
	CrearTarea(ctx context.Context, t modelos.Tarea) (modelos.Tarea, error)
	ListarTareas(ctx context.Context, ownerID, estado string, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	CambiarEstadoTarea(ctx context.Context, ownerID string, id int64, estado string) (modelos.Tarea, error)
	TareaPorID(ctx context.Context, ownerID string, id int64) (modelos.Tarea, error)
}

// Observaciones es donde queda el valor que vio una programacion.
type Observaciones interface {
	GuardarObservacion(ctx context.Context, o modelos.ObservacionProgramacion) (int64, error)
	UltimaObservacion(ctx context.Context, programacionID int64, clave string) (modelos.ObservacionProgramacion, bool, error)
	ObservacionesDeProgramacion(ctx context.Context, programacionID int64) ([]modelos.ObservacionProgramacion, error)
}

// RegistrarProactivas añade las cuatro herramientas de la fase 6.9.
func RegistrarProactivas(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaLeerFuente(ctx))
	r.Registrar(herramientaTarea(ctx))
	r.Registrar(herramientaProblema(ctx))
	r.Registrar(herramientaObservacion(ctx))
}

// --- lectura del propio codigo ---

// maximoFuente acota lo que devuelve una lectura.
//
// sin tope, un archivo grande se come el turno entero y el modelo gasta el
// presupuesto en leer en vez de en responder.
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
				// los dos argumentos son opcionales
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

// listarFuentes enumera los .go del proyecto, que es lo que se pregunta.
func listarFuentes(base string) (string, error) {
	var rutas []string
	err := filepath.WalkDir(base, func(ruta string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // un directorio ilegible no debe cortar el listado
		}
		if d.IsDir() {
			// las dependencias no son mi codigo y son miles de archivos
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

// leerFuente devuelve un archivo, numerado de línea.
//
// el número de línea importa: sin él el modelo no puede citar dónde lo vio ni
// pedir "desde la 120" cuando el archivo no cabe.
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

// rutaSegura impide que una ruta con ".." lea fuera del proyecto.
func rutaSegura(base, ruta string) (string, error) {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(filepath.Join(base, filepath.FromSlash(strings.TrimSpace(ruta))))
	if err != nil {
		return "", err
	}
	// el separador final evita que /base-otro pase por estar dentro de /base
	if abs != absBase && !strings.HasPrefix(abs, absBase+string(os.PathSeparator)) {
		return "", fmt.Errorf("%q está fuera del código del proyecto", ruta)
	}
	if _, err := os.Stat(abs); err != nil {
		return "", fmt.Errorf("no encontré %q", ruta)
	}
	return abs, nil
}

// --- task ---

func herramientaTarea(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "task",
		Descripcion: "Apunta o retoma trabajo en curso. Úsala para no perder un encargo de varias vueltas " +
			"y para ver qué quedó pendiente.",
		Esquema: objeto(map[string]any{
			"accion":   texto("listar | crear | empezar | terminar | cancelar"),
			"id":       numero("id de la tarea, para empezar, terminar o cancelar"),
			"titulo":   texto("título corto, al crear"),
			"detalle":  texto("qué hay que hacer, al crear"),
			"vence":    texto("fecha límite AAAA-MM-DD, si la hay"),
			"abiertas": booleano("al listar: true para ver sólo lo que queda vivo"),
		}, "accion"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Accion   string `json:"accion"`
				ID       any    `json:"id"`
				Titulo   string `json:"titulo"`
				Detalle  string `json:"detalle"`
				Vence    string `json:"vence"`
				Abiertas bool   `json:"abiertas"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if ctx.Tareas == nil {
				return "", errors.New("no hay tareas configuradas en este turno")
			}

			switch strings.ToLower(strings.TrimSpace(in.Accion)) {
			case "listar", "":
				return listarTareas(c, ctx, in.Abiertas)

			case "crear":
				if strings.TrimSpace(in.Titulo) == "" {
					return "", errors.New("falta el título")
				}
				t := modelos.Tarea{
					OwnerID: ctx.owner(),
					Titulo:  strings.TrimSpace(in.Titulo),
					Detalle: in.Detalle,
					Estado:  modelos.TareaPendiente,
					Origen:  modelos.TareaManual,
				}
				if strings.TrimSpace(in.Vence) != "" {
					fecha, err := parsearFecha(in.Vence)
					if err != nil {
						return "", err
					}
					t.Vence = fecha
				}
				creada, err := ctx.Tareas.CrearTarea(c, t)
				if err != nil {
					return "", fmt.Errorf("no pude apuntar la tarea: %w", err)
				}
				return "tarea #" + fmt.Sprint(creada.ID) + " apuntada: " + creada.Titulo, nil

			case "empezar", "terminar", "cancelar":
				id, err := parsearID(in.ID)
				if err != nil {
					return "", err
				}
				estado := map[string]string{
					"empezar":  modelos.TareaEnCurso,
					"terminar": modelos.TareaHecha,
					"cancelar": modelos.TareaCancelada,
				}[strings.ToLower(strings.TrimSpace(in.Accion))]

				cambiada, err := ctx.Tareas.CambiarEstadoTarea(c, ctx.owner(), id, estado)
				if err != nil {
					return "", fmt.Errorf("no pude cambiar la tarea #%d: %w", id, err)
				}
				return lineaTarea(cambiada), nil

			default:
				return "", fmt.Errorf("%q no es una acción: usa listar, crear, empezar, terminar o cancelar", in.Accion)
			}
		},
	}
}

func listarTareas(c context.Context, ctx *Contexto, abiertas bool) (string, error) {
	ts, err := ctx.Tareas.ListarTareas(c, ctx.owner(), "", abiertas, 20)
	if err != nil {
		return "", err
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

// lineaTarea formatea una tarea para que la lea el modelo.
func lineaTarea(t modelos.Tarea) string {
	extra := ""
	if t.Vence != nil {
		extra = ", vence " + t.Vence.Format("2006-01-02")
	}
	if t.Origen != modelos.TareaManual && t.Origen != "" {
		extra += ", la abrí yo"
	}
	return fmt.Sprintf("#%d [%s] %s%s", t.ID, t.Estado, t.Titulo, extra)
}

// --- proactive_issue ---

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

			// el problema se apunta como tarea proactiva: ya hay una tabla,
			// una lista y una forma de cerrarlo, y el dueño lo ve en el mismo
			// sitio que lo que el pidio
			t, err := ctx.Tareas.CrearTarea(c, modelos.Tarea{
				OwnerID: ctx.owner(),
				Titulo:  "[problema] " + strings.TrimSpace(in.Titulo),
				Detalle: "gravedad: " + gravedad + "\n" + in.Detalle,
				Estado:  modelos.TareaPendiente,
				Origen:  modelos.TareaProactiva,
			})
			if err != nil {
				return "", fmt.Errorf("no pude abrir el problema: %w", err)
			}
			return fmt.Sprintf("problema #%d abierto (%s)", t.ID, gravedad), nil
		},
	}
}

// --- schedule_record_observation ---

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

			// el valor anterior se lee ANTES de guardar: despues ya es el nuevo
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
				// la primera vez no hay cambio: decirlo evita que el modelo
				// anuncie una novedad que no existe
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
