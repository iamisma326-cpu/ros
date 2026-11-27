package servicios

import (
	"context"
	"strings"
	"testing"
)

// Lo que se puede y lo que no se puede hacer en lote, y cómo se le cuenta la
// conversación al modelo cuando pide una sugerencia.

func TestEnLoteRechazaLoQueNoExiste(t *testing.T) {
	bandeja := NuevoServicioBandeja(nil)

	if _, err := bandeja.EnLote(context.Background(), "borrar-todo", []string{"a@s"}, ""); err == nil {
		t.Fatal("una acción inventada no puede pasar")
	}
	if _, err := bandeja.EnLote(context.Background(), "leido", nil, ""); err == nil {
		t.Fatal("sin chats no hay lote")
	}
	muchos := make([]string, 501)
	for i := range muchos {
		muchos[i] = "chat"
	}
	if _, err := bandeja.EnLote(context.Background(), "leido", muchos, ""); err == nil {
		t.Fatal("500 chats es el tope: más que eso es un accidente, no una intención")
	}
	if _, err := bandeja.EnLote(context.Background(), "etiquetar", []string{"a@s"}, "  "); err == nil {
		t.Fatal("etiquetar sin etiqueta no puede pasar")
	}
}

func TestSumaSinRepetir(t *testing.T) {
	// la etiqueta que ya está no se duplica
	actuales := []string{"mayorista", "lima"}
	if got := sumaSinRepetir(actuales, "lima"); len(got) != 2 {
		t.Errorf("no tendría que duplicar: %v", got)
	}
	got := sumaSinRepetir(actuales, "urgente")
	if len(got) != 3 || got[2] != "urgente" {
		t.Errorf("tendría que añadirla al final: %v", got)
	}
	// y las anteriores siguen enteras: un lote no borra trabajo previo
	if got[0] != "mayorista" || got[1] != "lima" {
		t.Errorf("se perdió alguna etiqueta anterior: %v", got)
	}
}

func TestTranscripcionDelChatCuentaQuienHabló(t *testing.T) {
	mensajes := []MensajeBandeja{
		{DesdeMi: false, Texto: "hola, ¿tienen envío a Trujillo?"},
		{DesdeMi: true, Texto: "sí, llega en 48 horas"},
		{DesdeMi: false, Caption: "foto del pedido"},
		{DesdeMi: false, Texto: "   "}, // vacío: no se le enseña al modelo
	}
	texto := TranscripcionDelChat(mensajes, 15)
	for _, esperado := range []string{
		"Cliente: hola, ¿tienen envío a Trujillo?",
		"Nosotros: sí, llega en 48 horas",
		"Cliente: foto del pedido",
	} {
		if !strings.Contains(texto, esperado) {
			t.Errorf("falta %q en la transcripción:\n%s", esperado, texto)
		}
	}
	if strings.Count(texto, "\n") != 2 {
		t.Errorf("las líneas vacías no tendrían que aparecer:\n%s", texto)
	}

	// solo se mandan las últimas: el modelo no necesita la conversación entera
	corto := TranscripcionDelChat(mensajes, 1)
	if strings.Contains(corto, "Trujillo") {
		t.Errorf("con límite 1 solo va el último mensaje con texto:\n%s", corto)
	}
}

func TestLaInstruccionPideSoloElMensaje(t *testing.T) {
	instruccion := InstruccionDeSugerencia("Cliente: ¿cuánto cuesta?")
	if !strings.Contains(instruccion, "Cliente: ¿cuánto cuesta?") {
		t.Error("la instrucción tiene que llevar la conversación")
	}
	if !strings.Contains(instruccion, "Solo el mensaje") {
		t.Error("hay que pedir solo el mensaje: si no, el modelo explica lo que hizo")
	}
}
