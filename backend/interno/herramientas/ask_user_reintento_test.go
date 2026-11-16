package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/modelos"
)

// transporteQueFallaUnaVez deja pasar el segundo envio.
//
// simula el corte pasajero de red: el primero no llega, el segundo si.
type transporteQueFallaUnaVez struct {
	envios
	veces *int
}

func (t *transporteQueFallaUnaVez) Enviar(_ context.Context, _ string, texto string) (string, error) {
	*t.veces++
	if *t.veces == 1 {
		return "", errors.New("connection reset by peer")
	}
	t.textos = append(t.textos, texto)
	return "wamid.reintento", nil
}

// transporteQueSiempreFalla agota el reintento.
type transporteQueSiempreFalla struct {
	envios
	veces *int
}

func (t *transporteQueSiempreFalla) Enviar(_ context.Context, _ string, _ string) (string, error) {
	*t.veces++
	return "", errors.New("sin red")
}

// conPreguntar arma el contexto con una pregunta apuntada y devuelve ask_user.
func conPreguntar(t *testing.T, wa canal.Transporte) (Herramienta, *modelos.Pregunta) {
	t.Helper()
	var p modelos.Pregunta
	resp, _ := "", ""
	ctx := &Contexto{
		ChatJID: "j@s.whatsapp.net", MsgID: "m1",
		WA: wa, Pregunta: &p, Respuesta: &resp,
	}
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)
	h, ok := r.Buscar("ask_user")
	if !ok {
		t.Fatal("no existe ask_user")
	}
	return h, &p
}

// TestAskUserReintentaUnaVez: un corte de red no puede costar la pregunta.
//
// sin el reintento el dueno se queda sin nada que responder y el turno muere
// esperando una pregunta que nadie vio.
func TestAskUserReintentaUnaVez(t *testing.T) {
	veces := 0
	wa := &transporteQueFallaUnaVez{veces: &veces}
	h, p := conPreguntar(t, wa)

	args, _ := json.Marshal(map[string]any{
		"pregunta": "¿A cuál de los dos clientes te refieres?",
		"opciones": []string{"Al de Lima", "Al de Trujillo"},
	})

	res, err := h.Ejecutar(context.Background(), args)
	if err != nil {
		t.Fatalf("el reintento no funciono: %v", err)
	}
	if *wa.veces != 2 {
		t.Errorf("esperaba 2 intentos y hubo %d", *wa.veces)
	}
	if len(wa.textos) != 1 {
		t.Fatalf("esperaba un mensaje entregado y hay %d", len(wa.textos))
	}
	if !strings.Contains(wa.textos[0], "¿A cuál de los dos clientes") {
		t.Errorf("la pregunta entregada no la contiene: %q", wa.textos[0])
	}
	if !strings.Contains(wa.textos[0], "1. Al de Lima") {
		t.Errorf("las opciones no van numeradas: %q", wa.textos[0])
	}
	if p.Texto == "" {
		t.Error("no apunto la pregunta: el turno no quedaria esperando")
	}
	if !strings.Contains(res, "esperando") {
		t.Errorf("el resultado no dice que queda esperando: %q", res)
	}
}

// TestAskUserSoloReintentaUnaVez: dos intentos, no un bucle.
func TestAskUserSoloReintentaUnaVez(t *testing.T) {
	veces := 0
	wa := &transporteQueSiempreFalla{veces: &veces}
	h, _ := conPreguntar(t, wa)

	args, _ := json.Marshal(map[string]any{
		"pregunta": "¿Sigo?", "opciones": []string{"Sí", "No"},
	})

	if _, err := h.Ejecutar(context.Background(), args); err == nil {
		t.Fatal("esperaba error con dos fallos")
	}
	if *wa.veces != 2 {
		t.Errorf("esperaba exactamente 2 intentos y hubo %d", *wa.veces)
	}
}

// TestAskUserNoDejaPreguntaSiNoLlego: si no se entrego, el turno no puede
// quedarse esperando una respuesta que nadie ha visto.
func TestAskUserNoDejaPreguntaSiNoLlego(t *testing.T) {
	veces := 0
	wa := &transporteQueSiempreFalla{veces: &veces}
	h, p := conPreguntar(t, wa)

	args, _ := json.Marshal(map[string]any{
		"pregunta": "¿Sigo?", "opciones": []string{"Sí", "No"},
	})

	if _, err := h.Ejecutar(context.Background(), args); err == nil {
		t.Fatal("esperaba error")
	}
	if p.Texto != "" {
		t.Errorf("dejo una pregunta apuntada que nunca se entrego: %q", p.Texto)
	}
}
