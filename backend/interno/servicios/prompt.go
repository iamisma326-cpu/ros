// prompt: arma el system prompt del turno.
//
// los bloques de texto viven en prompt/*.md y no como strings de Go: se leen y
// se corrigen sin tocar codigo, y un diff de texto se revisa de verdad.
package servicios

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"ros/backend/interno/modelos"
	"time"
)

//go:embed prompt/*.md
var bloquesPrompt embed.FS

// ordenDeBloques fija en que orden se concatenan. el orden importa: la
// identidad va primero y las herramientas al final, que es lo mas cercano a la
// pregunta del usuario.
var ordenDeBloques = []string{
	"identidad.md",
	"honestidad.md",
	"memoria.md",
	"herramientas.md",
	"contexto.md",
}

// Habilidad es una guia del catalogo.
//
// la descripcion no es adorno: es lo que dice cuando usar esa guia. sin ella
// el agente sabe que las habilidades existen pero no para que sirven, y no
// las lee nunca.
type Habilidad struct {
	Nombre      string
	Descripcion string
}

// AppDelPrompt es una app conectada, resumida para el prompt.
//
// existe para que el agente no tenga que gastar una vuelta del turno llamando
// a `apps` antes de cada accion: los nombres ya estan aqui.
type AppDelPrompt struct {
	Slug   string
	Nombre string
	Cuenta string
	// Acciones solo se rellena cuando cada accion es una herramienta propia.
	// si la app tiene demasiadas, se queda detras de `app_tool` y nombrarlas
	// aqui seria mentir: el modelo las llamaria y no existirian.
	Acciones []string
	// Total es cuantas acciones tiene la app, para decirlo aunque no quepan
	Total int
	// Suelta dice si sus acciones son herramientas propias de este turno
	Suelta bool
}

// MaximoAccionesSueltas es el tope de acciones que se exponen una por una.
//
// vive aqui porque lo necesitan los dos lados: el registro para decidir que
// herramienta se crea, y el prompt para no anunciar como herramienta algo que
// se quedo detras de `app_tool`.
const MaximoAccionesSueltas = 24

// CabenSueltas dice si las acciones de una app se exponen una por una.
//
// dos topes, y el segundo importa mas de lo que parece: el buscador de composio
// tiene 22 acciones pero sus esquemas suman 42.000 caracteres, once mil tokens
// en CADA turno, el doble de lo que ya viaja. por debajo del tope de caracteres
// se van detras de `app_tool` y se llega a ellas con `buscar_herramientas`.
//
// vive en servicios porque el prompt y el registro tienen que contestar lo
// mismo: si el prompt las anuncia como herramientas y el registro no las crea,
// el modelo llama a algo que no existe.
func CabenSueltas(hs []modelos.HerramientaDescubierta) bool {
	if len(hs) == 0 || len(hs) > MaximoAccionesSueltas {
		return false
	}
	total := 0
	for _, h := range hs {
		total += len(h.Esquema) + len(h.Descripcion)
	}
	return total <= maximoCaracteresSueltos
}

// maximoCaracteresSueltos es el gasto del turno en definiciones de acciones.
const maximoCaracteresSueltos = 12000

// maximoAccionesEnElPrompt acota la lista que se le mete al prompt.
const maximoAccionesEnElPrompt = 24

// ContextoPrompt es lo que cambia de un turno a otro.
type ContextoPrompt struct {
	// nombre con el que el dueño se refiere a si mismo, si se sabe
	NombreDueno string
	Ahora       time.Time
	Zona        string
	// notas de memoria relevantes, ya formateadas
	Memoria []string
	// habilidades disponibles, para que sepa que existen y cuando usarlas
	Habilidades []Habilidad
	// Apps son las integraciones conectadas con sus acciones
	Apps []AppDelPrompt
	// Canal es por donde el dueno esta leyendo: web o whatsapp.
	Canal string
	// Conversaciones es cuantas conversaciones tiene en Rous, y Conversacion
	// como se llama la que esta leyendo. cero = no se pudo consultar
	Conversaciones int
	Conversacion   string
}

// ArmarSystemPrompt junta los bloques y añade el contexto variable.
//
// si falta un bloque no falla: un prompt sin el bloque de memoria sigue
// sirviendo. fallar el turno entero por un archivo ausente seria peor.
func ArmarSystemPrompt(ctx ContextoPrompt) string {
	partes := make([]string, 0, len(ordenDeBloques)+3)

	for _, nombre := range ordenDeBloques {
		texto, err := bloquesPrompt.ReadFile("prompt/" + nombre)
		if err != nil {
			continue
		}
		limpio := strings.TrimSpace(string(texto))
		if limpio != "" {
			partes = append(partes, limpio)
		}
	}

	if bloque := bloqueVariables(ctx); bloque != "" {
		partes = append(partes, bloque)
	}

	return strings.Join(partes, "\n\n")
}

// bloqueVariables es la parte que cambia en cada turno.
func bloqueVariables(ctx ContextoPrompt) string {
	var b strings.Builder

	b.WriteString("## Contexto de este turno\n\n")

	// sin esto el modelo asume whatsapp y contesta "no puedo enviar el
	// mensaje, whatsapp no esta conectado" aunque el dueno este escribiendo
	// en el chat web, donde send_message siempre funciona
	if ctx.Canal == modelos.CanalWeb {
		b.WriteString("El dueño te está leyendo en el chat web de Rous ✨. send_message entrega el mensaje en ese mismo chat: no hace falta WhatsApp y no debes pedirlo.\n")
	}

	if ctx.NombreDueno != "" {
		fmt.Fprintf(&b, "Le hablas a %s.\n", ctx.NombreDueno)
	}

	// el dato va servido para que «¿cuantos chats tengo?» no gaste una vuelta
	// ni acabe en «no tengo acceso». si no se pudo leer, se calla: es peor
	// decir un numero inventado que no decir ninguno
	if ctx.Conversaciones > 0 {
		if ctx.Conversacion != "" {
			fmt.Fprintf(&b, "En Rous ✨ tienes %d conversaciones guardadas; esta es «%s».\n",
				ctx.Conversaciones, ctx.Conversacion)
		} else {
			fmt.Fprintf(&b, "En Rous ✨ tienes %d conversaciones guardadas.\n", ctx.Conversaciones)
		}
		b.WriteString("Si te piden los nombres o las fechas, sácalos con `conversation_list`; no los inventes.\n")
	}

	if !ctx.Ahora.IsZero() {
		zona := ctx.Zona
		if zona == "" {
			zona = "UTC"
		}
		loc, err := time.LoadLocation(zona)
		if err != nil {
			loc = time.UTC
		}
		local := ctx.Ahora.In(loc)
		fmt.Fprintf(&b, "Ahora es %s (%s).\n",
			local.Format("2006-01-02 15:04 lunes"), zona)
		b.WriteString("Si el dueño dice «hoy» o «mañana», habla en su hora local.\n")
	}

	if len(ctx.Memoria) > 0 {
		b.WriteString("\n### Lo que recuerdas\n\n")
		notas := append([]string(nil), ctx.Memoria...)
		sort.Strings(notas)
		for _, n := range notas {
			fmt.Fprintf(&b, "- %s\n", n)
		}
	}

	if len(ctx.Habilidades) > 0 {
		b.WriteString("\n### Habilidades disponibles\n\n")
		hab := append([]Habilidad(nil), ctx.Habilidades...)
		sort.Slice(hab, func(i, j int) bool { return hab[i].Nombre < hab[j].Nombre })
		b.WriteString("Cada línea es una guía escrita para una tarea concreta. " +
			"Léela con la herramienta `skills` antes de improvisar:\n\n")
		for _, h := range hab {
			if h.Descripcion == "" {
				fmt.Fprintf(&b, "- %s\n", h.Nombre)
				continue
			}
			fmt.Fprintf(&b, "- **%s**: %s\n", h.Nombre, h.Descripcion)
		}
	}

	if len(ctx.Apps) > 0 {
		b.WriteString("\n### Aplicaciones conectadas\n\n")
		b.WriteString("Están conectadas y funcionan ahora mismo. Dalo por hecho: no hace falta " +
			"comprobarlo con `apps` (esa lista es el catálogo de lo que se *podría* conectar).\n\n")
		apps := append([]AppDelPrompt(nil), ctx.Apps...)
		sort.Slice(apps, func(i, j int) bool { return apps[i].Slug < apps[j].Slug })
		for _, a := range apps {
			nombre := a.Nombre
			if nombre == "" {
				nombre = a.Slug
			}
			fmt.Fprintf(&b, "- **%s** (`%s`)", nombre, a.Slug)
			if a.Cuenta != "" {
				fmt.Fprintf(&b, " — %s", a.Cuenta)
			}
			if !a.Suelta {
				// una app con muchas acciones no cabe como herramientas: decirlo
				// para que el modelo no invente nombres que no existen
				fmt.Fprintf(&b, " — %d acciones, demasiadas para tenerlas una por una: "+
					"búscalas con `buscar_herramientas` y ejecútalas con `app_tool` "+
					"(slug `%s`)\n", a.Total, a.Slug)
				continue
			}
			if len(a.Acciones) == 0 {
				b.WriteString(" — sin acciones\n")
				continue
			}
			fmt.Fprintf(&b, " — cada acción es una herramienta propia, llámala por su nombre: %s\n",
				strings.Join(a.Acciones, ", "))
		}
	}

	return strings.TrimSpace(b.String())
}

// BloquesDisponibles lista los .md que hay, para poder detectar que falta uno.
// existe para el test que compara contra el golden.
func BloquesDisponibles() []string {
	entradas, err := fs.ReadDir(bloquesPrompt, "prompt")
	if err != nil {
		return nil
	}
	salida := make([]string, 0, len(entradas))
	for _, e := range entradas {
		if !e.IsDir() {
			salida = append(salida, e.Name())
		}
	}
	sort.Strings(salida)
	return salida
}
