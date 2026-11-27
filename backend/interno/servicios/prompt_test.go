package servicios

import (
	"strings"
	"testing"
	"time"
)

func TestBloquesDelPromptExisten(t *testing.T) {
	hay := map[string]bool{}
	for _, n := range BloquesDisponibles() {
		hay[n] = true
	}

	for _, esperado := range ordenDeBloques {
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

func TestPromptSeLlamaRous(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	if !strings.Contains(p, "Te llamas Rous ✨") {
		t.Error("el prompt no dice como se llama el agente")
	}
	if strings.Contains(p, "Sonda") {
		t.Error("el prompt sigue con el nombre viejo")
	}
}

func TestElNombreLlevaSiempreElEmoji(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	for i, trozo := range strings.Split(p, "Rous")[1:] {
		if !strings.HasPrefix(trozo, " ✨") {
			t.Errorf("el Rous numero %d va sin el emoji, detras viene %q", i+1, recortar(trozo, 24))
		}
	}
}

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

func TestPromptCallaSiNoHayConversaciones(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})
	if strings.Contains(p, "conversaciones guardadas") {
		t.Errorf("no deberia hablar de conversaciones sin dato:\n%s", p)
	}
}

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

func TestPromptListaHabilidadesSinDescripcion(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{
		Habilidades: []Habilidad{{Nombre: "crm-bandeja"}},
	})
	if !strings.Contains(p, "crm-bandeja") {
		t.Error("la habilidad sin descripcion no aparece")
	}
}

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

func TestPromptSinContextoNoDejaSeccionVacia(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})
	if strings.Contains(p, "## Contexto de este turno") && strings.Contains(p, "\n\n\n") {
		t.Error("quedo una seccion vacia")
	}
}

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

func TestPromptDiceDondeEstaCadaCosa(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})

	for _, esperado := range []string{
		"## Dónde está cada cosa en Rous ✨",
		"**Chat** (`/`)",
		"**Bandeja** (`/inbox`)",
		"**Clientes** (`/crm/contactos`)",
		"**El agente** (`/agentes`)",
		"**Panel** (`/panel`)",
		"**Agenda** (`/tasks`)",
		"El buscador (⌘K o Ctrl+K) encuentra cualquier pantalla",
		"Los canales se conectan en Ajustes → Cuentas y conexiones → WhatsApp y Telegram",
		"Ajustes",
	} {
		if !strings.Contains(p, esperado) {
			t.Errorf("el mapa de la interfaz no tiene %q", esperado)
		}
	}
	if strings.Contains(p, "Configuración → Integraciones") {
		t.Error("el prompt manda a una pantalla que no existe")
	}
	if !strings.Contains(p, "Telegram se conecta en WhatsApp y Telegram") {
		t.Error("el prompt no explica cómo se conecta Telegram")
	}
	if strings.Contains(p, "**Canales** (`/channels`)") || strings.Contains(p, "**Ventas** (`/ventas`)") {
		t.Error("el prompt manda a apartados que ya no existen en la barra")
	}
}

func TestPromptPintaElEstadoRealDeLaApp(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{
		EstadoApp: &EstadoDeLaApp{
			Canales: []CanalDeLaApp{
				{Nombre: "Chat web", Estado: "disponible"},
				{Nombre: "WhatsApp", Estado: "conectado", Detalle: "número 51999888777"},
				{Nombre: "Telegram", Estado: "no disponible en esta versión"},
			},
			AppsConectadas: 2,
			TareasAbiertas: 3,
			TareasProximas: []string{"Llamar a Ana (vence 2026-11-20)"},
		},
	})

	for _, esperado := range []string{
		"### Estado real de Rous ✨ ahora mismo",
		"**WhatsApp**: conectado",
		"51999888777",
		"**Telegram**: no disponible en esta versión",
		"**Apps conectadas**: 2",
		"**Tareas abiertas en Agenda**: 3",
		"Llamar a Ana",
	} {
		if !strings.Contains(p, esperado) {
			t.Errorf("el estado de la app no dice %q:\n%s", esperado, p)
		}
	}
}

func TestPromptCallaElEstadoSiNoLoHay(t *testing.T) {
	p := ArmarSystemPrompt(ContextoPrompt{})
	if strings.Contains(p, "## Estado real de Rous") {
		t.Error("inventó un estado de la app sin datos")
	}
}
