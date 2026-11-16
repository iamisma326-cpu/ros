package herramientas

import (
	"context"
	"encoding/json"
	"testing"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/servicios"
)

// TestElTurnoRealLlevaLaPregunta es el hermano de
// TestElTurnoRealLlevaLasHerramientas, para ask_user.
//
// RegistrarParaTurno no copiaba ContextoHerramientas.Pregunta al Contexto, asi
// que ask_user mandaba la pregunta y el turno NO quedaba esperando: el dueno
// contestaba y su respuesta abria un turno nuevo sin contexto. la pregunta
// llegaba, la conversacion no. ningun test lo veia porque armaban el Contexto
// a mano, igual que paso con las programaciones.
func TestElTurnoRealLlevaLaPregunta(t *testing.T) {
	wa := &envios{}
	var resp, estado string
	var pregunta modelos.Pregunta

	r := RegistrarParaTurno("../../habilidades")(servicios.ContextoHerramientas{
		ChatJID: "j@s.whatsapp.net", MsgID: "m1", WA: wa,
		Respuesta: &resp, Estado: &estado,
		OwnerID: "dueno", HiloID: 1,
		Pregunta: &pregunta,
	})

	args, _ := json.Marshal(map[string]any{
		"pregunta": "¿A cuál cliente le mando el presupuesto?",
		"opciones": []string{"Cliente A", "Cliente B"},
	})
	if _, err := r.Ejecutar(context.Background(), "ask_user", args); err != nil {
		t.Fatalf("ask_user fallo: %v", err)
	}

	// la pregunta se mando
	if len(wa.textos) == 0 {
		t.Fatal("la pregunta no llego por whatsapp")
	}
	// y sobre todo: el turno queda esperando
	if pregunta.Texto == "" {
		t.Fatal("el turno no quedo esperando: la respuesta del dueno abriria un turno nuevo")
	}
	if len(pregunta.Opciones) != 2 {
		t.Errorf("la pregunta guardada lleva %d opciones", len(pregunta.Opciones))
	}
}

// TestElTurnoRealLlevaElEstado cubre set_status por la misma ruta.
func TestElTurnoRealLlevaElEstado(t *testing.T) {
	wa := &envios{}
	var resp, estado string

	r := RegistrarParaTurno("../../habilidades")(servicios.ContextoHerramientas{
		ChatJID: "j@s.whatsapp.net", MsgID: "m1", WA: wa,
		Respuesta: &resp, Estado: &estado, OwnerID: "dueno", HiloID: 1,
	})

	args, _ := json.Marshal(map[string]any{"texto": "revisando la bandeja"})
	if _, err := r.Ejecutar(context.Background(), "set_status", args); err != nil {
		t.Fatalf("set_status fallo: %v", err)
	}
	if estado == "" {
		t.Error("el estado no llego al turno: el dueno no veria el progreso")
	}
}
