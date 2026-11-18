package controladores

import (
	"encoding/json"
	"testing"

	"ros/backend/interno/modelos"
)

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

func TestUnTurnoEnEsperaNoSePintaComoTerrado(t *testing.T) {
	if obtenido := estadoUIdeTurno("esperando"); obtenido != "waiting" {
		t.Errorf("un turno esperando respuesta sale %q, esperaba waiting", obtenido)
	}
}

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

func TestSinOpcionesNoHayTarjeta(t *testing.T) {
	if bloque := opcionesUI("42", nil); bloque != nil {
		t.Errorf("sin opciones deberia ser nil, salio %+v", bloque)
	}
}

func TestUnTurnoEsperandoSinPreguntaNoPintaBurbujaVacia(t *testing.T) {
	if p := preguntaUITurno(nil); p != nil {
		t.Errorf("sin pregunta deberia ser nil, salio %+v", p)
	}
	if p := preguntaUITurno(&modelos.Pregunta{Texto: "   "}); p != nil {
		t.Errorf("una pregunta vacia deberia ser nil, salio %+v", p)
	}
}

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
