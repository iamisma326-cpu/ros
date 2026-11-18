// el prompt: que los bloques existan, que se junten en orden y que el contexto
// variable aparezca sin romper el resto.
package servicios

import (
	"strings"
	"testing"
	"time"
)

// si alguien borra un bloque, el prompt se queda cojo sin que nada falle.
// esta prueba es lo que lo detecta.
func TestBloquesDelPromptExisten(t *testing.T) {
	hay := map[string]bool{}
	for _, n := range BloquesDisponibles() {
		hay[n] = true
	}

	for _, esperado := range ordenDeBloques {
		// contexto.md es opcional: el contexto variable se genera, no se lee
		if esperado == "contexto.md" {
			continue
		}
		if !hay[esperado] {
			t.Errorf("falta el bloque %q", esperado)
		}
	}
}

func TestPromptJuntaLosBloques(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	for _, esperado := range []string{"Rous ✨", "Honestidad", "Memoria", "Herramientas"} {
		if !strings.Contains(p, esperado) {
			t.Errorf("el prompt no tiene %q", esperado)
		}
	}
}

// el nombre del agente es parte del producto: si el bloque de identidad vuelve
// a decir "Sonda" (el nombre viejo del proyecto del que viene ros), el dueño lo
// nota antes que este test y el agente contesta que se llama otra cosa.
func TestPromptSeLlamaRous(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	if !strings.Contains(p, "Te llamas Rous ✨") {
		t.Error("el prompt no dice como se llama el agente")
	}
	if strings.Contains(p, "Sonda") {
		t.Error("el prompt sigue con el nombre viejo")
	}
}

// la marca es "Rous ✨" con el emoji pegado: si alguien edita el prompt y deja
// un "Rous" pelado, el agente empezaria a contestar su nombre sin el ✨.
func TestElNombreLlevaSiempreElEmoji(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	for i, trozo := range strings.Split(p, "Rous")[1:] {
		if !strings.HasPrefix(trozo, " ✨") {
			t.Errorf("el Rous numero %d va sin el emoji, detras viene %q", i+1, recortar(trozo, 24))
		}
	}
}

// el producto no es un CRM: el agente es personal y emprendedor. si el bloque
// de identidad vuelve a decir "el asistente del CRM", lo primero que contesta
// cuando le preguntan que es es que es parte de un CRM, y no lo es.
func TestPromptDiceQueEsAgenteYNoCRM(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	if !strings.Contains(p, "agente personal") {
		t.Error("el prompt no dice que es un agente personal")
	}
	if !strings.Contains(p, "emprendedor") {
		t.Error("el prompt no dice que es emprendedor")
	}
	if !strings.Contains(p, "No eres un CRM") {
		t.Error("el prompt no aclara que no es un CRM")
	}
	if strings.Contains(p, "asistente del dueño de este CRM") {
		t.Error("el prompt se presenta como el asistente de un CRM")
	}
}

// el orden importa: la identidad va primero.
func TestPromptEmpiezaPorLaIdentidad(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})
	identidad := strings.Index(p, "Eres Rous ✨")
	herramientas := strings.Index(p, "## Herramientas")

	if identidad < 0 || herramientas < 0 {
		t.Fatal("faltan bloques")
	}
	if identidad > herramientas {
		t.Error("la identidad deberia ir antes de las herramientas")
	}
}

func TestPromptIncluyeContexto(t *testing.T) {
	ahora := time.Date(2026, 11, 15, 10, 30, 0, 0, time.UTC)
	p := ArmarSystemPrompt(ContextoPrompt{
		NombreDueno: "Isma",
		Ahora:       ahora,
		Zona:        "UTC",
		Memoria:     []string{"prefiere respuestas cortas"},
		Habilidades: []Habilidad{{Nombre: "visual-replies", Descripcion: "Explica con imagenes."}},
	})

	for _, esperado := range []string{"Isma", "2026-11-15", "prefiere respuestas cortas", "visual-replies"} {
		if !strings.Contains(p, esperado) {
			t.Errorf("falta %q en el prompt", esperado)
		}
	}
}

// el turno real contesta «no tengo acceso a la bandeja del CRM» cuando le
// preguntan cuantos chats hay. el numero viaja en el prompt para que no tenga
// que buscarlo ni inventarlo
func TestPromptDiceCuantasConversacionesHay(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{
		Conversaciones: 3,
		Conversacion:   "El 503 y la cuenta",
	})
	for _, esperado := range []string{"Rous ✨ tienes 3 conversaciones", "El 503 y la cuenta", "conversation_list"} {
		if !strings.Contains(p, esperado) {
			t.Errorf("falta %q en el prompt:\n%s", esperado, p)
		}
	}
}

// sin el dato no se dice nada: un cero o un «no sé» en el prompt es peor que
// el silencio, porque el modelo lo repite como si fuera cierto
func TestPromptCallaSiNoHayConversaciones(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})
	if strings.Contains(p, "conversaciones guardadas") {
		t.Errorf("no deberia hablar de conversaciones sin dato:\n%s", p)
	}
}

// la descripcion es lo que dice cuando usar la guia. sin ella el agente ve
// una lista de nombres y no sabe por que leerlos.
func TestPromptIncluyeLaDescripcionDeCadaHabilidad(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{
		Habilidades: []Habilidad{
			{Nombre: "calendar", Descripcion: "Planifica el dia y resuelve conflictos."},
			{Nombre: "shopping", Descripcion: "Compara precios y plazos de devolucion."},
		},
	})

	for _, esperado := range []string{
		"calendar", "Planifica el dia y resuelve conflictos.",
		"shopping", "Compara precios y plazos de devolucion.",
	} {
		if !strings.Contains(p, esperado) {
			t.Errorf("falta %q en el prompt", esperado)
		}
	}
}

// una habilidad sin descripcion se lista igual: el nombre solo ya dice algo.
func TestPromptListaHabilidadesSinDescripcion(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{
		Habilidades: []Habilidad{{Nombre: "crm-bandeja"}},
	})
	if !strings.Contains(p, "crm-bandeja") {
		t.Error("la habilidad sin descripcion no aparece")
	}
}

// dos turnos con los mismos datos deben producir el mismo prompt: si no, la
// cache del modelo se invalida en cada llamada.
func TestPromptEsDeterminista(t *testing.T) {
	ctx := ContextoPrompt{
		NombreDueno: "Isma",
		Ahora:       time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Zona:        "UTC",
		Memoria:     []string{"b", "a", "c"},
		Habilidades: []Habilidad{{Nombre: "z"}, {Nombre: "y"}},
	}
	if ArmarSystemPrompt(ctx) != ArmarSystemPrompt(ctx) {
		t.Fatal("el prompt cambia entre llamadas iguales")
	}
}

// sin contexto variable no debe quedar una seccion vacia colgando.
func TestPromptSinContextoNoDejaSeccionVacia(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})
	if strings.Contains(p, "## Contexto de este turno") && strings.Contains(p, "\n\n\n") {
		t.Error("quedo una seccion vacia")
	}
}

// el prompt tiene que decir qué hacer cuando la acción no está en la lista: es
// el caso de las apps grandes, que no caben enteras en el turno.
func TestElPromptMandaBuscarCuandoLaAccionNoEsta(t *testing.T) {
	texto := ArmarSystemPrompt(ContextoPrompt{
		Apps: []AppDelPrompt{{Slug: "slack", Nombre: "Slack", Acciones: []string{"slack_enviar_mensaje"}}},
	})
	if !strings.Contains(texto, "buscar_herramientas") {
		t.Error("el prompt no ofrece buscar_herramientas")
	}
	if !strings.Contains(texto, "app_tool") {
		t.Error("el prompt no dice con qué se llama lo que se encuentre")
	}
}
