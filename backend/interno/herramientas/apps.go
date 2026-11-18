package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

type Apps interface {
	ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error)
	LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error)
}

func RegistrarApps(r *Registro, ctx *Contexto) {
	registrarAccionesSueltas(r, ctx)
	r.Registrar(herramientaApps(ctx))
	r.Registrar(herramientaAppTool(ctx))
}

const maximoHerramientasPorApp = 40

const maximoAccionesSueltas = servicios.MaximoAccionesSueltas

const maximoAccionesEnElTurno = 48

func registrarAccionesSueltas(r *Registro, ctx *Contexto) {
	total := 0
	for _, app := range ctx.AppsConectadas {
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

func nombreDeAccion(slug, accion string) string {
	return servicios.NombreDeAccion(slug, accion)
}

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
				in.Argumentos = sueltosDe(args)
			}
			if in.Slug == "" || in.Herramienta == "" {
				return "", fmt.Errorf("hacen falta `slug` y `herramienta`")
			}

			in.Herramienta = sinPrefijoDeApp(in.Slug, in.Herramienta)

			return ctx.Apps.LlamarApp(c, ctx.OwnerID, in.Slug, in.Herramienta, in.Argumentos)
		},
	}
}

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

func slugsDe(apps []modelos.AppDelTurno) string {
	nombres := make([]string, 0, len(apps))
	for _, a := range apps {
		nombres = append(nombres, a.Slug)
	}
	return strings.Join(nombres, ", ")
}

func sinPrefijoDeApp(slug, herramienta string) string {
	accion := strings.TrimSpace(herramienta)
	for _, separador := range []string{".", "_", ":"} {
		accion = strings.TrimPrefix(accion, slug+separador)
	}
	return strings.TrimSpace(accion)
}
