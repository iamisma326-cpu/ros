package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const maximoResultados = 8

const maximoConEsquema = 4

func RegistrarBuscarHerramientas(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaBuscarHerramientas(r, ctx))
}

type resultadoBuscado struct {
	invoca  string
	nombre  string
	desc    string
	esquema any
	app     string
	accion  string
	directa bool
	puntaje int
}

func herramientaBuscarHerramientas(r *Registro, ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "buscar_herramientas",
		Descripcion: "Busca entre TODAS las herramientas disponibles, incluidas las acciones de las apps " +
			"conectadas que no ves en la lista. Devuelve el nombre exacto y el esquema exacto. " +
			"Úsala cuando necesites algo que no está entre tus herramientas, en vez de adivinar.",
		Esquema: objeto(map[string]any{
			"consulta": texto("qué quieres hacer o el nombre de la herramienta, ej: «enviar mensaje a un canal»"),
		}, "consulta"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Consulta string `json:"consulta"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			q := strings.ToLower(strings.TrimSpace(in.Consulta))
			if q == "" {
				return "", errors.New("hace falta decir qué buscar")
			}

			encontradas := buscarEnTodo(r, ctx, q)
			if len(encontradas) == 0 {
				return fmt.Sprintf("no hay ninguna herramienta que encaje con %q. "+
					"las apps conectadas son: %s", in.Consulta, slugsConectados(ctx)), nil
			}
			if len(encontradas) > maximoResultados {
				encontradas = encontradas[:maximoResultados]
			}
			return describirResultados(in.Consulta, encontradas), nil
		},
	}
}

func buscarEnTodo(r *Registro, ctx *Contexto, q string) []resultadoBuscado {
	var salida []resultadoBuscado

	if r != nil {
		for _, d := range r.Definiciones() {
			if d.Nombre == "buscar_herramientas" {
				continue
			}
			if p := puntuar(d.Nombre, d.Descripcion, q); p > 0 {
				salida = append(salida, resultadoBuscado{
					invoca:  d.Nombre,
					nombre:  d.Nombre,
					desc:    d.Descripcion,
					esquema: d.Esquema,
					directa: true,
					puntaje: p,
				})
			}
		}
	}

	for _, app := range ctx.AppsConectadas {
		for _, h := range app.Herramientas {
			directa := nombreDeAccion(app.Slug, h.Nombre)
			if _, ya := r.Buscar(directa); ya {
				continue
			}
			if p := puntuar(h.Nombre, h.Descripcion, q); p > 0 {
				salida = append(salida, resultadoBuscado{
					invoca:  "app_tool",
					nombre:  h.Nombre,
					desc:    h.Descripcion,
					esquema: esquemaDeAccion(h.Esquema),
					app:     app.Slug,
					accion:  h.Nombre,
					puntaje: p,
				})
			}
		}
	}

	sort.SliceStable(salida, func(i, j int) bool {
		if salida[i].puntaje != salida[j].puntaje {
			return salida[i].puntaje > salida[j].puntaje
		}
		return salida[i].nombre < salida[j].nombre
	})
	return salida
}

func puntuar(nombre, descripcion, q string) int {
	n, d := strings.ToLower(nombre), strings.ToLower(descripcion)
	switch {
	case n == q:
		return 100
	case strings.Contains(n, q):
		return 80
	case strings.Contains(q, n):
		return 70
	}
	puntaje := 0
	for _, p := range strings.FieldsFunc(q, func(r rune) bool {
		return r == ' ' || r == ',' || r == '_' || r == '!' || r == '.'
	}) {
		if len(p) < 4 || relleno[p] {
			continue
		}
		if strings.Contains(limpiarSeparadores(n), p) {
			puntaje += 20
		} else if strings.Contains(limpiarSeparadores(d), p) {
			puntaje += 10
		}
	}
	return puntaje
}

var relleno = map[string]bool{
	"para": true, "como": true, "este": true, "esta": true, "esto": true,
	"desde": true, "sobre": true, "todos": true, "todas": true, "hacer": true,
	"puedo": true, "quiero": true, "necesito": true, "dame": true,
}

func limpiarSeparadores(s string) string {
	return strings.NewReplacer("_", " ", "-", " ").Replace(s)
}

func describirResultados(consulta string, res []resultadoBuscado) string {
	var b strings.Builder
	if len(res) == 1 {
		fmt.Fprintf(&b, "una herramienta encaja con %q:\n", consulta)
	} else {
		fmt.Fprintf(&b, "%d herramientas encajan con %q:\n", len(res), consulta)
	}
	for i, r := range res {
		if r.directa {
			fmt.Fprintf(&b, "\n- %s — %s\n", r.nombre, r.desc)
			if i < maximoConEsquema {
				fmt.Fprintf(&b, "  argumentos: %s\n", esquemaCompacto(r.esquema))
			}
			continue
		}
		fmt.Fprintf(&b, "\n- %s.%s — %s\n", r.app, r.nombre, r.desc)
		fmt.Fprintf(&b, "  se llama con app_tool: {\"app\":%q,\"herramienta\":%q,...}\n", r.app, r.accion)
		if i < maximoConEsquema {
			fmt.Fprintf(&b, "  argumentos: %s\n", esquemaCompacto(r.esquema))
		}
	}
	if len(res) > maximoConEsquema {
		b.WriteString("\nlas que no llevan argumentos: búscalas por su nombre exacto para ver el esquema.\n")
	}
	return b.String()
}

func esquemaCompacto(v any) string {
	crudo, err := json.Marshal(v)
	if err != nil {
		return "(sin esquema)"
	}
	s := string(crudo)
	if len(s) > 700 {
		s = s[:700] + "…"
	}
	return s
}

func slugsConectados(ctx *Contexto) string {
	if len(ctx.AppsConectadas) == 0 {
		return "ninguna"
	}
	nombres := make([]string, 0, len(ctx.AppsConectadas))
	for _, a := range ctx.AppsConectadas {
		nombres = append(nombres, a.Slug)
	}
	sort.Strings(nombres)
	return strings.Join(nombres, ", ")
}
