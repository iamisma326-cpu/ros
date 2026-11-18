package herramientas

import (
	"context"
	"encoding/json"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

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

	if len(wa.textos) == 0 {
		t.Fatal("la pregunta no llego por whatsapp")
	}
	if pregunta.Texto == "" {
		t.Fatal("el turno no quedo esperando: la respuesta del dueno abriria un turno nuevo")
	}
	if len(pregunta.Opciones) != 2 {
		t.Errorf("la pregunta guardada lleva %d opciones", len(pregunta.Opciones))
	}
}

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
