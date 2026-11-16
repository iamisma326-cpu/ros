// lo que la interfaz portada de nod necesita del backend: que las formas
// sean exactamente las que espera, porque no hay adaptador en el cliente.
//
// si un campo cambia de nombre aqui, la interfaz no falla con un error de
// tipos: pinta un chat vacio. por eso se comprueban las claves del json.
package controladores

import (
	"encoding/json"
	"testing"

	"ros/backend/interno/modelos"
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

// TestLaPreguntaLlegaComoBloqueDeOpciones: ask_user guarda opciones de texto,
// pero la interfaz espera {options:[{id,label}], multiple}. si el id no viaja
// al pulsar no se puede saber que opcion eligio.
func TestLaPreguntaLlegaComoBloqueDeOpciones(t *testing.T) {
	bloque := opcionesUI("42", []string{"Llamar al cliente", "Mandarle un correo"})
	if bloque == nil {
		t.Fatal("una pregunta con opciones se convirtio en nil")
	}
	if len(bloque.Options) != 2 {
		t.Fatalf("salieron %d opciones, esperaba 2", len(bloque.Options))
	}
	if bloque.Options[0].Label != "Llamar al cliente" {
		t.Errorf("la etiqueta salio %q", bloque.Options[0].Label)
	}
	if bloque.Options[0].ID == "" || bloque.Options[1].ID == bloque.Options[0].ID {
		t.Errorf("los ids tienen que existir y ser distintos: %q y %q",
			bloque.Options[0].ID, bloque.Options[1].ID)
	}
	if bloque.Multiple {
		t.Error("ask_user pide una opcion; multiple no deberia ser true")
	}
}

// TestLosIdsDeOpcionSonEstables: si el id cambia entre dos cargas de
// /api/state, la interfaz remonta la tarjeta y pierde lo que estabas
// escribiendo en el campo libre.
func TestLosIdsDeOpcionSonEstables(t *testing.T) {
	uno := opcionesUI("42", []string{"a", "b"})
	dos := opcionesUI("42", []string{"a", "b"})
	for i := range uno.Options {
		if uno.Options[i].ID != dos.Options[i].ID {
			t.Errorf("el id de la opcion %d cambio entre cargas: %q y %q",
				i, uno.Options[i].ID, dos.Options[i].ID)
		}
	}
}

// TestSinOpcionesNoHayTarjeta: una pregunta sin opciones no tiene nada que
// pulsar; mandar un bloque vacio dejaria una tarjeta en blanco.
func TestSinOpcionesNoHayTarjeta(t *testing.T) {
	if bloque := opcionesUI("42", nil); bloque != nil {
		t.Errorf("sin opciones deberia ser nil, salio %+v", bloque)
	}
}

// TestUnTurnoEsperandoSinPreguntaNoPintaBurbujaVacia.
func TestUnTurnoEsperandoSinPreguntaNoPintaBurbujaVacia(t *testing.T) {
	if p := preguntaUITurno(nil); p != nil {
		t.Errorf("sin pregunta deberia ser nil, salio %+v", p)
	}
	if p := preguntaUITurno(&modelos.Pregunta{Texto: "   "}); p != nil {
		t.Errorf("una pregunta vacia deberia ser nil, salio %+v", p)
	}
}

// TestLaPreguntaViajaEnElTurno: /api/state tiene que decir que se pregunto.
// el estado 'waiting' por si solo no dice que hay que contestar.
func TestLaPreguntaViajaEnElTurno(t *testing.T) {
	turno := turnoUI{
		ID:       "7",
		Status:   "waiting",
		Question: preguntaUITurno(&modelos.Pregunta{Texto: "¿Le llamo?", Opciones: []string{"si", "no"}}),
	}
	cuerpo, err := json.Marshal(turno)
	if err != nil {
		t.Fatal(err)
	}
	var leido map[string]any
	if err := json.Unmarshal(cuerpo, &leido); err != nil {
		t.Fatal(err)
	}
	pregunta, hay := leido["question"].(map[string]any)
	if !hay {
		t.Fatalf("el turno no lleva la pregunta: %s", cuerpo)
	}
	if pregunta["text"] != "¿Le llamo?" {
		t.Errorf("el texto salio %v", pregunta["text"])
	}
}
