// lo que la interfaz portada de nod necesita del backend: que las formas
// sean exactamente las que espera, porque no hay adaptador en el cliente.
//
// si un campo cambia de nombre aqui, la interfaz no falla con un error de
// tipos: pinta un chat vacio. por eso se comprueban las claves del json.
package controladores

import (
	"encoding/json"
	"testing"
)

// TestEstadoTieneLasClavesDeLaInterfaz: /api/state sin threadId deja el chat
// en blanco, y sin messages la interfaz cree que no hay nada.
func TestEstadoTieneLasClavesDeLaInterfaz(t *testing.T) {
	cuerpo, err := json.Marshal(estadoUI{
		ThreadID:      "5d5552bc-9665-42ea-b011-40366a35974d",
		Messages:      []mensajeUI{},
		Turns:         []turnoUI{},
		Tasks:         []any{},
		Activity:      []any{},
		Configuration: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	var leido map[string]any
	if err := json.Unmarshal(cuerpo, &leido); err != nil {
		t.Fatal(err)
	}

	for _, clave := range []string{"threadId", "messages", "turns", "configuration"} {
		if _, hay := leido[clave]; !hay {
			t.Errorf("falta la clave %q: la interfaz se quedaria en blanco", clave)
		}
	}
}

// TestMensajeTieneLasClavesDeLaInterfaz: el rol y el texto son lo que
// distingue un globo del otro.
func TestMensajeTieneLasClavesDeLaInterfaz(t *testing.T) {
	cuerpo, err := json.Marshal(mensajeUI{
		ID:          "1",
		Role:        "user",
		Text:        "hola",
		CreatedAt:   "2026-11-16T04:43:26Z",
		Attachments: []any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	var leido map[string]any
	if err := json.Unmarshal(cuerpo, &leido); err != nil {
		t.Fatal(err)
	}

	for _, clave := range []string{"id", "role", "text", "createdAt", "attachments"} {
		if _, hay := leido[clave]; !hay {
			t.Errorf("falta la clave %q en el mensaje", clave)
		}
	}
	if leido["role"] != "user" {
		t.Errorf("el rol salio %v", leido["role"])
	}
}

// TestTraduccionDeEstados: la interfaz entiende done/failed/running/queued,
// no los estados internos. si uno no mapea, el turno se pinta como en cola
// para siempre.
func TestTraduccionDeEstados(t *testing.T) {
	casos := map[string]string{
		"queued":    "queued",
		"running":   "running",
		"done":      "succeeded",
		"failed":    "failed",
		"cancelled": "cancelled",
	}
	for interno, esperado := range casos {
		if obtenido := estadoUIdeTurno(interno); obtenido != esperado {
			t.Errorf("%q -> %q, esperaba %q", interno, obtenido, esperado)
		}
	}
}

// TestUnTurnoEnEsperaNoSePintaComoTerrado: cuando el agente pregunta, el
// turno queda 'esperando'. la interfaz tiene que verlo como en curso, no
// como terminado, o la pregunta no se muestra.
func TestUnTurnoEnEsperaNoSePintaComoTerrado(t *testing.T) {
	if obtenido := estadoUIdeTurno("esperando"); obtenido != "waiting" {
		t.Errorf("un turno esperando respuesta sale %q, esperaba waiting", obtenido)
	}
}
