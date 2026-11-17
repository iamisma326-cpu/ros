// buscar_herramientas: encontrar una herramienta por nombre o por para qué sirve.
//
// por qué existe: a cada turno se le manda al modelo un juego acotado de
// herramientas (48 acciones de apps como mucho, 24 por app). una app enorme
// —slack, gmail— no cabe: sus acciones se quedan detrás de `app_tool` y el
// modelo solo ve una lista de nombres, sin esquema. ahí vuelve el problema del
// turno 103: adivinar parámetros cuesta una vuelta entera cada vez.
//
// esto es lo que hace nod (`SEARCH_TOOLS` en runtime/integrations.ts): buscar
// sin exponerlo todo. el modelo pregunta «enviar mensaje», recibe el nombre
// exacto, el esquema exacto y cómo llamarlo, y acierta a la primera.
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// maximoResultados acota lo que se le devuelve al modelo: una lista de 40
// esquemas es peor que no buscar.
const maximoResultados = 8

// maximoConEsquema es cuántos resultados llevan el esquema completo. los demás
// van con el nombre, para pedirlos por su nombre exacto si hacen falta.
const maximoConEsquema = 4

// RegistrarBuscarHerramientas añade buscar_herramientas.
func RegistrarBuscarHerramientas(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaBuscarHerramientas(r, ctx))
}

// resultadoBuscado es una herramienta que puede llamar el modelo.
type resultadoBuscado struct {
	// como se llama: el nombre de la herramienta, o app_tool
	invoca  string
	nombre  string // nombre exacto para el modelo
	desc    string
	esquema any
	app     string // solo si va por app_tool
	accion  string // solo si va por app_tool
	directa bool   // ya está registrada como herramienta propia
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

// buscarEnTodo mira las herramientas del turno y todas las acciones de las apps
// conectadas, y ordena: nombre exacto, nombre que contiene, descripción.
func buscarEnTodo(r *Registro, ctx *Contexto, q string) []resultadoBuscado {
	var salida []resultadoBuscado

	// lo ya registrado: si está aquí, se llama por su nombre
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

	// lo que no cabe en la lista: las acciones de cada app conectada
	for _, app := range ctx.AppsConectadas {
		for _, h := range app.Herramientas {
			directa := nombreDeAccion(app.Slug, h.Nombre)
			// si ya es una herramienta propia, se contó arriba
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

// puntuar dice cuánto encaja una herramienta con la consulta. 0 es "no encaja".
func puntuar(nombre, descripcion, q string) int {
	n, d := strings.ToLower(nombre), strings.ToLower(descripcion)
	switch {
	case n == q:
		return 100
	case strings.Contains(n, q):
		return 80
	case strings.Contains(q, n):
		// el modelo escribió una frase y el nombre está dentro
		return 70
	}
	puntaje := 0
	for _, p := range strings.FieldsFunc(q, func(r rune) bool {
		return r == ' ' || r == ',' || r == '_' || r == '!' || r == '.'
	}) {
		// las palabras cortas y las de relleno no distinguen nada: «una» está
		// en «una acción» de casi todas las descripciones y hacía que media
		// lista encajara con cualquier consulta
		if len(p) < 4 || relleno[p] {
			continue
		}
		// se compara sin guiones ni guiones bajos: «anadir_filas» y
		// «añadir filas» son la misma cosa para quien busca
		if strings.Contains(limpiarSeparadores(n), p) {
			puntaje += 20
		} else if strings.Contains(limpiarSeparadores(d), p) {
			puntaje += 10
		}
	}
	return puntaje
}

// relleno son las palabras que no dicen de qué herramienta se habla.
var relleno = map[string]bool{
	"para": true, "como": true, "este": true, "esta": true, "esto": true,
	"desde": true, "sobre": true, "todos": true, "todas": true, "hacer": true,
	"puedo": true, "quiero": true, "necesito": true, "dame": true,
}

func limpiarSeparadores(s string) string {
	return strings.NewReplacer("_", " ", "-", " ").Replace(s)
}

// describirResultados arma la respuesta: nombre, para qué sirve y con qué
// argumentos, sin gastar un esquema entero por resultado.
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

// esquemaCompacto imprime el json-schema en una línea: los esquemas bonitos de
// varias líneas gastan tokens y no aportan nada al modelo.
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
