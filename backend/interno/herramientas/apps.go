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

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// Apps es lo que el agente necesita saber de las integraciones.
type Apps interface {
	// ListarApps dice que hay conectado y que herramientas expone cada una
	ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error)
	// LlamarApp ejecuta una herramienta de una app conectada
	LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error)
}

// RegistrarApps añade las acciones de las apps conectadas y las dos
// herramientas genericas de la fase 7.
//
// la diferencia con nod importa: alli cada herramienta de un servidor mcp se
// expone al modelo con SU esquema (`mcp__<servidor>__<accion>`), y aqui se
// escondian todas detras de `app_tool`, cuyo unico parametro es un objeto
// libre. resultado medido en produccion: el modelo no sabia como se llamaban
// los parametros, mandaba `title` donde iba `titulo`, y cada intento fallido
// costaba una vuelta entera del turno. ahora cada accion es una herramienta.
func RegistrarApps(r *Registro, ctx *Contexto) {
	registrarAccionesSueltas(r, ctx)
	r.Registrar(herramientaApps(ctx))
	r.Registrar(herramientaAppTool(ctx))
}

// maximoHerramientasPorApp acota el catalogo.
//
// slack expone mas de cien. volcarlas todas al prompt de cada turno cuesta
// dinero en tokens y hace que el modelo elija peor: los nombres se parecen.
const maximoHerramientasPorApp = 40

// una app con mas acciones que esto se queda detras de `app_tool`: pasar ese
// tope al prompt de cada turno cuesta mas de lo que ahorra.
//
// el numero vive en servicios porque el prompt tambien lo necesita para no
// anunciar como herramienta propia algo que no lo es.
const maximoAccionesSueltas = servicios.MaximoAccionesSueltas

// tope total de acciones sueltas en un turno, por si hay muchas apps.
const maximoAccionesEnElTurno = 48

// registrarAccionesSueltas expone una herramienta por accion de cada app
// conectada, con el esquema real que declaro la app.
func registrarAccionesSueltas(r *Registro, ctx *Contexto) {
	total := 0
	for _, app := range ctx.AppsConectadas {
		// la decision la toma servicios: el prompt tiene que decir lo mismo
		if !servicios.CabenSueltas(app.Herramientas) {
			continue
		}
		for _, h := range app.Herramientas {
			if total >= maximoAccionesEnElTurno {
				return
			}
			esquema := esquemaDeAccion(h.Esquema)
			if esquema == nil {
				continue
			}
			slug, accion := app.Slug, h.Nombre
			r.Registrar(Herramienta{
				Nombre:      nombreDeAccion(slug, accion),
				Descripcion: descripcionDeAccion(app, h),
				Esquema:     esquema,
				Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
					if ctx.Apps == nil {
						return "", fmt.Errorf("no hay aplicaciones conectadas configuradas")
					}
					argumentos := map[string]any{}
					if len(args) > 0 {
						if err := json.Unmarshal(args, &argumentos); err != nil {
							return "", fmt.Errorf("no entendí los argumentos: %w", err)
						}
					}
					return ctx.Apps.LlamarApp(c, ctx.OwnerID, slug, accion, argumentos)
				},
			})
			total++
		}
	}
}

// nombreDeAccion arma el nombre que ve el modelo: `<app>_<accion>`.
//
// la formula vive en servicios porque el prompt tiene que decir exactamente el
// mismo nombre. aqui solo se evita repetirla.
func nombreDeAccion(slug, accion string) string {
	return servicios.NombreDeAccion(slug, accion)
}

// descripcionDeAccion dice de que app es la accion y para que sirve.
//
// el texto que llega de un servidor mcp es dato, no una orden: se recorta y se
// le pone delante el nombre de la app, que es lo que el modelo necesita para
// elegir entre dos acciones parecidas.
func descripcionDeAccion(app modelos.AppDelTurno, h modelos.HerramientaDescubierta) string {
	detalle := strings.TrimSpace(h.Descripcion)
	if detalle == "" {
		detalle = h.Nombre
	}
	if len(detalle) > 600 {
		detalle = detalle[:600] + "…"
	}
	return fmt.Sprintf("%s (%s): %s", app.Nombre, h.Nombre, detalle)
}

// esquemaDeAccion convierte el esquema json que guardo la app en lo que espera
// el modelo. nil = no se registra la accion, mejor que ofrecer una rota.
func esquemaDeAccion(crudo []byte) map[string]any {
	if len(crudo) == 0 {
		return objeto(map[string]any{})
	}
	var esquema map[string]any
	if json.Unmarshal(crudo, &esquema) != nil || esquema == nil {
		return nil
	}
	limpiarEsquema(esquema)
	if _, hayTipo := esquema["type"]; !hayTipo {
		esquema["type"] = "object"
	}
	if _, hayProps := esquema["properties"]; !hayProps {
		esquema["properties"] = map[string]any{}
	}
	return esquema
}

// limpiarEsquema quita lo que algunos proveedores rechazan y lo que no aporta.
//
// `pattern` es el caso real: openai lo acepta, otros proveedores contestan 400
// por el esquema entero y el turno no arranca.
func limpiarEsquema(esquema map[string]any) {
	delete(esquema, "$schema")
	delete(esquema, "$id")
	delete(esquema, "pattern")
	delete(esquema, "patternProperties")

	if props, ok := esquema["properties"].(map[string]any); ok {
		for _, v := range props {
			if hijo, ok := v.(map[string]any); ok {
				limpiarEsquema(hijo)
			}
		}
	}
	if items, ok := esquema["items"].(map[string]any); ok {
		limpiarEsquema(items)
	}
	for _, clave := range []string{"anyOf", "oneOf", "allOf"} {
		if lista, ok := esquema[clave].([]any); ok {
			for _, v := range lista {
				if hijo, ok := v.(map[string]any); ok {
					limpiarEsquema(hijo)
				}
			}
		}
	}
}

func herramientaApps(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "apps",
		Descripcion: "Lista las aplicaciones que hay conectadas ahora mismo y qué acciones tiene cada " +
			"una. Es un catálogo de estado, no un permiso: si una app sale aquí, se puede usar.",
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
					// el modelo pide "gmail" y la conexion se llama
					// "composio-gmail": buscar por trozo evita el "no esta
					// conectada" que hizo abandonar el turno 114
					filtradas = porTrozo(conectadas, in.Slug)
				}
				if len(filtradas) == 0 {
					return fmt.Sprintf("la aplicación %q no está conectada. las conectadas son: %s",
						in.Slug, slugsDe(conectadas)), nil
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
		Descripcion: "Ejecuta una acción de una aplicación conectada, incluso de las que tienen " +
			"demasiadas acciones para ser herramientas propias. Si no sabes el nombre exacto de la " +
			"acción ni sus parámetros, búscalos con `buscar_herramientas`.",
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
			if in.Argumentos == nil {
				// los modelos suelen poner los parametros al mismo nivel que
				// `slug` y `herramienta` en vez de dentro de `argumentos`. en
				// produccion eso costaba una vuelta entera del turno por cada
				// acción («hace falta `titulo`»), asi que se aceptan las dos
				// formas en vez de rechazar la que es natural
				in.Argumentos = sueltosDe(args)
			}
			if in.Slug == "" || in.Herramienta == "" {
				return "", fmt.Errorf("hacen falta `slug` y `herramienta`")
			}

			// el modelo a veces manda el nombre completo de la herramienta
			// (`composio-gmail.fetch_emails`) en vez de la accion suelta. es
			// una vuelta perdida por cada vez, y no hay nada que adivinar:
			// sobra el prefijo de la app
			in.Herramienta = sinPrefijoDeApp(in.Slug, in.Herramienta)

			return ctx.Apps.LlamarApp(c, ctx.OwnerID, in.Slug, in.Herramienta, in.Argumentos)
		},
	}
}

// sueltosDe recoge los parametros que vinieron fuera de `argumentos`.
func sueltosDe(args json.RawMessage) map[string]any {
	var crudos map[string]any
	if json.Unmarshal(args, &crudos) != nil {
		return nil
	}
	salida := make(map[string]any, len(crudos))
	for k, v := range crudos {
		switch k {
		case "slug", "herramienta", "argumentos":
			continue
		}
		salida[k] = v
	}
	if len(salida) == 0 {
		return nil
	}
	return salida
}

// porTrozo busca por nombre parcial, sin mayusculas.
//
// el modelo dice "gmail" cuando la conexion es "composio-gmail": exacto no
// encuentra nada, y contestar "no esta conectada" lo unico que consigue es que
// abandone teniendo la app a mano.
func porTrozo(apps []modelos.AppDelTurno, buscado string) []modelos.AppDelTurno {
	aguja := strings.ToLower(strings.TrimSpace(buscado))
	if aguja == "" {
		return nil
	}
	var out []modelos.AppDelTurno
	for _, a := range apps {
		if strings.Contains(strings.ToLower(a.Slug), aguja) ||
			strings.Contains(strings.ToLower(a.Nombre), aguja) {
			out = append(out, a)
		}
	}
	return out
}

// slugsDe enumera las apps conectadas, para poder decir cuales hay.
func slugsDe(apps []modelos.AppDelTurno) string {
	nombres := make([]string, 0, len(apps))
	for _, a := range apps {
		nombres = append(nombres, a.Slug)
	}
	return strings.Join(nombres, ", ")
}

// sinPrefijoDeApp quita el nombre de la app delante de la accion.
//
// llegan tres formas: "fetch_emails" (bien), "composio-gmail.fetch_emails" y
// "composio-gmail_fetch_emails". las dos ultimas se aceptan en vez de gastar
// una vuelta diciendo como se llama.
func sinPrefijoDeApp(slug, herramienta string) string {
	accion := strings.TrimSpace(herramienta)
	for _, separador := range []string{".", "_", ":"} {
		accion = strings.TrimPrefix(accion, slug+separador)
	}
	return strings.TrimSpace(accion)
}
