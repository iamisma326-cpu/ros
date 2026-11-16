// las dos herramientas de la fase 7: ver que apps hay conectadas y usar una.
//
// sin esto, conectar una app no sirve para nada: el dueño autoriza en el panel
// y el agente nunca se enteraria de que ahora puede leer su correo.
//
// la eleccion de diseño importante: NO hay una herramienta por app ni por
// accion. una app de mcp expone sus propias herramientas al conectarse, y esas
// se llaman generico con `app_tool`. cablear a mano "leer_correo" o
// "crear_evento" obligaria a tocar codigo cada vez que un proveedor cambia.
package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"crm-wa/backend/interno/modelos"
)

// Apps es lo que el agente necesita saber de las integraciones.
type Apps interface {
	// ListarApps dice que hay conectado y que herramientas expone cada una
	ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error)
	// LlamarApp ejecuta una herramienta de una app conectada
	LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error)
}

// RegistrarApps añade las dos herramientas de la fase 7.
func RegistrarApps(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaApps(ctx))
	r.Registrar(herramientaAppTool(ctx))
}

// maximoHerramientasPorApp acota el catalogo.
//
// slack expone mas de cien. volcarlas todas al prompt de cada turno cuesta
// dinero en tokens y hace que el modelo elija peor: los nombres se parecen.
const maximoHerramientasPorApp = 40

func herramientaApps(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "apps",
		Descripcion: "Lista las aplicaciones conectadas (Gmail, Calendar, Notion, etc.) y qué puede hacer " +
			"con cada una. Úsala antes de decir que no puedes acceder a algo.",
		Esquema: objeto(map[string]any{
			"slug": texto("vacío lista todas; con un slug muestra el detalle de esa app"),
		}),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Apps == nil {
				return "no hay aplicaciones conectadas configuradas", nil
			}

			var in struct {
				Slug string `json:"slug"`
			}
			_ = json.Unmarshal(args, &in)

			conectadas, err := ctx.Apps.ListarApps(c, ctx.OwnerID)
			if err != nil {
				return "", fmt.Errorf("no pude leer las aplicaciones: %w", err)
			}

			if len(conectadas) == 0 {
				return "no hay ninguna aplicación conectada. el dueño puede conectarlas desde el panel", nil
			}

			filtradas := conectadas
			if in.Slug != "" {
				filtradas = nil
				for _, a := range conectadas {
					if a.Slug == in.Slug {
						filtradas = append(filtradas, a)
					}
				}
				if len(filtradas) == 0 {
					return fmt.Sprintf("la aplicación %q no está conectada", in.Slug), nil
				}
			}

			var b strings.Builder
			for _, a := range filtradas {
				b.WriteString("- " + a.Slug + " (" + a.Nombre + ")")
				if a.Cuenta != "" {
					b.WriteString(" — " + a.Cuenta)
				}
				b.WriteString("\n")

				// solo el nombre: los esquemas completos no caben en el turno
				nombres := make([]string, 0, len(a.Herramientas))
				for i, h := range a.Herramientas {
					if i >= maximoHerramientasPorApp {
						nombres = append(nombres, fmt.Sprintf("… y %d más",
							len(a.Herramientas)-maximoHerramientasPorApp))
						break
					}
					nombres = append(nombres, h.Nombre)
				}
				if len(nombres) > 0 {
					b.WriteString("  acciones: " + strings.Join(nombres, ", ") + "\n")
				}
			}
			return strings.TrimRight(b.String(), "\n"), nil
		},
	}
}

func herramientaAppTool(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "app_tool",
		Descripcion: "Ejecuta una acción de una aplicación conectada. Mira antes con la herramienta " +
			"`apps` qué acciones tiene cada una.",
		Esquema: objeto(map[string]any{
			"slug":        texto("la aplicación, ej: gmail"),
			"herramienta": texto("el nombre exacto de la acción, tal como lo devuelve `apps`"),
			"argumentos": map[string]any{
				"type":        "object",
				"description": "los parámetros de la acción",
			},
		}, "slug", "herramienta"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Apps == nil {
				return "no hay aplicaciones conectadas configuradas", nil
			}

			var in struct {
				Slug        string         `json:"slug"`
				Herramienta string         `json:"herramienta"`
				Argumentos  map[string]any `json:"argumentos"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if in.Slug == "" || in.Herramienta == "" {
				return "", fmt.Errorf("hacen falta `slug` y `herramienta`")
			}

			return ctx.Apps.LlamarApp(c, ctx.OwnerID, in.Slug, in.Herramienta, in.Argumentos)
		},
	}
}
