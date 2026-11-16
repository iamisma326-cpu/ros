// las cinco herramientas de memoria (fase 6.4).
//
// el agente no deberia volver a preguntar lo que ya sabe. estas herramientas
// son lo que hace que recuerde entre conversaciones.
//
// dos reglas que no son obvias:
//
//   - aprender es upsert, no insert: el indice parcial memoria_activa impide
//     duplicar, y un agente que duplica memoria se vuelve inutil en semanas
//   - olvidar archiva, no borra: el dueno puede decir "olvida eso" y luego
//     arrepentirse, y un borrado fisico no tiene vuelta
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

// slugValido es la misma regla que el check de la tabla. validar aqui da un
// error util en vez de un 23514 de postgres, que el modelo no sabria arreglar.
var slugValido = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Memoria es lo que las herramientas de memoria necesitan.
type Memoria interface {
	GuardarMemoria(ctx context.Context, m modelos.Memoria) (int64, error)
	BuscarMemoria(ctx context.Context, ownerID, consulta, area string, limite int) ([]modelos.Memoria, error)
	ArchivarMemoria(ctx context.Context, ownerID, area, slug, motivo, por string) error
	ContarMemoria(ctx context.Context, ownerID string) (map[string]int, error)
}

// RegistrarMemoria añade las cinco herramientas de la fase 6.4.
func RegistrarMemoria(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaAprender(ctx))
	r.Registrar(herramientaRecordar(ctx))
	r.Registrar(herramientaOlvidar(ctx))
	r.Registrar(herramientaControlMemoria(ctx))
	r.Registrar(herramientaLeerMemoria(ctx))
}

// tieneMemoria dice si hay almacen de verdad.
//
// comparar contra nil no basta: un puntero nil envuelto en la interfaz no es
// nil, y llamar a un metodo suyo revienta. es el fallo clasico de go, y en
// produccion seria un panico a media conversacion.
func (c *Contexto) tieneMemoria() bool {
	if c.Memoria == nil {
		return false
	}
	v := reflect.ValueOf(c.Memoria)
	return v.Kind() != reflect.Ptr || !v.IsNil()
}

// owner devuelve de quien es la memoria, con defecto.
func (c *Contexto) owner() string {
	if c.OwnerID != "" {
		return c.OwnerID
	}
	return "dueno"
}

// validarNota comprueba area, slug y texto antes de tocar la base.
func validarNota(area, slug, texto string) error {
	if !modelos.AreaValida(area) {
		return fmt.Errorf("area invalida: %q (validas: %s)", area, strings.Join(modelos.AreasMemoria, ", "))
	}
	if !slugValido.MatchString(slug) {
		return fmt.Errorf("slug invalido: %q (minusculas, numeros y guiones; ej: cafe-favorito)", slug)
	}
	if strings.TrimSpace(texto) == "" {
		return errors.New("el texto no puede estar vacio")
	}
	if len([]rune(texto)) > 4000 {
		return errors.New("el texto pasa de 4000 caracteres; resume")
	}
	return nil
}

// --- memory_learn ---

func herramientaAprender(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "memory_learn",
		Descripcion: "Guarda un dato del dueno para no volver a preguntarlo. Si ya existe una nota con el mismo slug, la actualiza.",
		Esquema: objeto(map[string]any{
			"area": enum(modelos.AreasMemoria,
				"donde encaja: sobre-mi, preferencias, personas, rutinas o lecciones"),
			"slug":  texto("identificador corto y estable, en minusculas y con guiones (ej: cafe-favorito)"),
			"texto": texto("lo que hay que recordar, en una frase clara"),
			"estado": enum(modelos.EstadosMemoria,
				"stated si el dueno lo dijo, observed si lo dedujiste, tentative si no estas seguro"),
		}, "area", "slug", "texto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Area   string `json:"area"`
				Slug   string `json:"slug"`
				Texto  string `json:"texto"`
				Estado string `json:"estado"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			if err := validarNota(in.Area, in.Slug, in.Texto); err != nil {
				return "", err
			}
			if in.Estado == "" {
				in.Estado = modelos.MemoriaObservada
			}
			if !modelos.EstadoMemoriaValido(in.Estado) {
				return "", fmt.Errorf("estado invalido: %q", in.Estado)
			}
			if !ctx.tieneMemoria() {
				return "", errors.New("no hay memoria configurada en este turno")
			}

			_, err := ctx.Memoria.GuardarMemoria(c, modelos.Memoria{
				OwnerID: ctx.owner(), Area: in.Area, Slug: in.Slug,
				Texto: in.Texto, Estado: in.Estado,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("guardado en %s/%s", in.Area, in.Slug), nil
		},
	}
}

// --- memory_find ---

func herramientaRecordar(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "memory_find",
		Descripcion: "Busca en lo que ya sabes del dueno. Usalo antes de preguntarle algo que podria haberte dicho antes.",
		Esquema: objeto(map[string]any{
			"consulta": texto("palabra o frase a buscar; vacio = todas"),
			"area":     enum(append([]string{""}, modelos.AreasMemoria...), "limitar a un area; vacio = todas"),
			"limite":   entero("cuantas notas devolver como maximo (defecto 10)"),
		}),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Consulta string `json:"consulta"`
				Area     string `json:"area"`
				Limite   int    `json:"limite"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			if in.Area != "" && !modelos.AreaValida(in.Area) {
				return "", fmt.Errorf("area invalida: %q", in.Area)
			}
			if in.Limite <= 0 {
				in.Limite = 10
			}
			if !ctx.tieneMemoria() {
				return "", errors.New("no hay memoria configurada en este turno")
			}

			notas, err := ctx.Memoria.BuscarMemoria(c, ctx.owner(), in.Consulta, in.Area, in.Limite)
			if err != nil {
				return "", err
			}
			if len(notas) == 0 {
				return "no encontré nada sobre eso", nil
			}

			var b strings.Builder
			for _, n := range notas {
				fmt.Fprintf(&b, "[%s/%s · %s] %s\n", n.Area, n.Slug, n.Estado, n.Texto)
			}
			return strings.TrimRight(b.String(), "\n"), nil
		},
	}
}

// --- memory_forget ---

func herramientaOlvidar(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "memory_forget",
		Descripcion: "Archiva una nota para que deje de usarse. No la borra: se puede recuperar si el dueno se arrepiente.",
		Esquema: objeto(map[string]any{
			"area":   enum(modelos.AreasMemoria, "area donde esta la nota"),
			"slug":   texto("slug de la nota a archivar"),
			"motivo": texto("por que se archiva; queda guardado"),
		}, "area", "slug"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Area   string `json:"area"`
				Slug   string `json:"slug"`
				Motivo string `json:"motivo"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			if !modelos.AreaValida(in.Area) {
				return "", fmt.Errorf("area invalida: %q", in.Area)
			}
			if !ctx.tieneMemoria() {
				return "", errors.New("no hay memoria configurada en este turno")
			}

			err := ctx.Memoria.ArchivarMemoria(c, ctx.owner(), in.Area, in.Slug, in.Motivo, "agente")
			if errors.Is(err, repositorios.ErrMemoriaNoExiste) {
				return fmt.Sprintf("no habia ninguna nota %s/%s", in.Area, in.Slug), nil
			}
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("archivada %s/%s", in.Area, in.Slug), nil
		},
	}
}

// --- memory_control ---

func herramientaControlMemoria(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "memory_control",
		Descripcion: "Corrige una nota existente. Usalo cuando el dueno se desdice de algo ya guardado. Si la nota no existe, no la crea.",
		Esquema: objeto(map[string]any{
			"area":  enum(modelos.AreasMemoria, "area donde esta la nota"),
			"slug":  texto("slug de la nota a corregir"),
			"texto": texto("el texto nuevo, completo"),
			"estado": enum(modelos.EstadosMemoria,
				"stated si el dueno lo confirmo ahora, observed si lo dedujiste"),
		}, "area", "slug", "texto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Area   string `json:"area"`
				Slug   string `json:"slug"`
				Texto  string `json:"texto"`
				Estado string `json:"estado"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			if err := validarNota(in.Area, in.Slug, in.Texto); err != nil {
				return "", err
			}
			if in.Estado == "" {
				in.Estado = modelos.MemoriaDicha
			}
			if !modelos.EstadoMemoriaValido(in.Estado) {
				return "", fmt.Errorf("estado invalido: %q", in.Estado)
			}
			if !ctx.tieneMemoria() {
				return "", errors.New("no hay memoria configurada en este turno")
			}

			// se comprueba que exista antes de escribir: un upsert crearia una
			// nota nueva y el modelo creeria que corrigio algo que no estaba
			notas, err := ctx.Memoria.BuscarMemoria(c, ctx.owner(), in.Slug, in.Area, 5)
			if err != nil {
				return "", err
			}
			var existe bool
			for _, n := range notas {
				if n.Slug == in.Slug {
					existe = true
					break
				}
			}
			if !existe {
				return fmt.Sprintf("no existe %s/%s; usa memory_learn para crearla", in.Area, in.Slug), nil
			}

			_, err = ctx.Memoria.GuardarMemoria(c, modelos.Memoria{
				OwnerID: ctx.owner(), Area: in.Area, Slug: in.Slug,
				Texto: in.Texto, Estado: in.Estado,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("corregida %s/%s", in.Area, in.Slug), nil
		},
	}
}

// --- memory_read ---

func herramientaLeerMemoria(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "memory_read",
		Descripcion: "Lee una nota concreta, o dice cuanto sabes del dueno por area si no se le da slug.",
		Esquema: objeto(map[string]any{
			"area": enum(append([]string{""}, modelos.AreasMemoria...), "area de la nota; vacio = resumen por area"),
			"slug": texto("slug de la nota; vacio = resumen por area"),
		}),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if !ctx.tieneMemoria() {
				return "", errors.New("no hay memoria configurada en este turno")
			}

			var in struct {
				Area string `json:"area"`
				Slug string `json:"slug"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}

			// con area y slug lee esa nota; sin nada, resume por area
			if in.Area != "" && in.Slug != "" {
				if !modelos.AreaValida(in.Area) {
					return "", fmt.Errorf("area invalida: %q", in.Area)
				}
				notas, err := ctx.Memoria.BuscarMemoria(c, ctx.owner(), in.Slug, in.Area, 5)
				if err != nil {
					return "", err
				}
				for _, n := range notas {
					if n.Slug == in.Slug {
						return fmt.Sprintf("[%s/%s · %s] %s", n.Area, n.Slug, n.Estado, n.Texto), nil
					}
				}
				return fmt.Sprintf("no hay ninguna nota %s/%s", in.Area, in.Slug), nil
			}

			porArea, err := ctx.Memoria.ContarMemoria(c, ctx.owner())
			if err != nil {
				return "", err
			}
			if len(porArea) == 0 {
				return "todavía no sé nada del dueño", nil
			}

			var b strings.Builder
			total := 0
			for _, area := range modelos.AreasMemoria {
				if n, hay := porArea[area]; hay && n > 0 {
					fmt.Fprintf(&b, "%s: %d notas\n", area, n)
					total += n
				}
			}
			fmt.Fprintf(&b, "total: %d notas", total)
			return b.String(), nil
		},
	}
}
