// la interfaz escucha `data.type` en el primer nivel del evento SSE. el sobre
// {tipo, dato} que se publicaba antes no llegaba a ningun handler, asi que la
// conversacion no se refrescaba y las respuestas del agente solo aparecian al
// recargar. esto fija el contrato del cable.
package servicios

import (
	"encoding/json"
	"testing"
)

// publicarYLeer se suscribe antes de publicar: el difusor solo reparte a quien
// ya esta escuchando, igual que el SSE real.
func publicarYLeer(t *testing.T, dif Difusion) map[string]any {
	t.Helper()
	d := NuevoDifusor()
	canal, baja := d.Suscribir()
	defer baja()
	d.Publicar(dif)

	var evento map[string]any
	if err := json.Unmarshal(<-canal, &evento); err != nil {
		t.Fatalf("el evento no es json: %v", err)
	}
	return evento
}

func TestPublicarVaPlano(t *testing.T) {
	evento := publicarYLeer(t, Difusion{Tipo: "refresh", Dato: map[string]any{
		"type":     "delta",
		"threadId": "hilo-1",
		"turnId":   "27",
		"text":     "hola",
		"done":     true,
	}})
	if evento["type"] != "delta" {
		t.Fatalf("type %v, queria delta", evento["type"])
	}
	if _, hay := evento["dato"]; hay {
		t.Fatal("el sobre no debe viajar: la interfaz lee type en el primer nivel")
	}
	if _, hay := evento["tipo"]; hay {
		t.Fatal("el sobre no debe viajar: la interfaz lee type en el primer nivel")
	}
	if evento["threadId"] != "hilo-1" || evento["text"] != "hola" {
		t.Fatalf("evento incompleto: %v", evento)
	}
}

// los eventos que no son de la interfaz (mensajes de whatsapp) no traen type:
// se les pone el del sobre para no perder el discriminador.
func TestPublicarPoneElTipoSiFalta(t *testing.T) {
	evento := publicarYLeer(t, Difusion{Tipo: "mensaje", Dato: map[string]any{"Texto": "hola"}})
	if evento["type"] != "mensaje" {
		t.Fatalf("type %v, queria mensaje", evento["type"])
	}
}

// un tipo ya presente manda: el sobre no lo pisa.
func TestPublicarRespetaElTipoDelDato(t *testing.T) {
	evento := publicarYLeer(t, Difusion{Tipo: "refresh", Dato: map[string]any{"type": "refresh"}})
	if evento["type"] != "refresh" {
		t.Fatalf("type %v, queria refresh", evento["type"])
	}
}
