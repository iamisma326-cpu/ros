package transportes

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// el historial trae el texto en sitios distintos segun el tipo de mensaje.
// si esto falla, se importan mensajes vacios o se pierden las fotos con pie.
func TestTextoDeProto(t *testing.T) {
	casos := []struct {
		nombre   string
		mensaje  *waE2E.Message
		esperado string
	}{
		{
			nombre:   "conversacion simple",
			mensaje:  &waE2E.Message{Conversation: proto.String("hola")},
			esperado: "hola",
		},
		{
			nombre: "texto extendido",
			mensaje: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String("con enlace"),
			}},
			esperado: "con enlace",
		},
		{
			nombre: "imagen con pie",
			mensaje: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
				Caption: proto.String("mira esto"),
			}},
			esperado: "mira esto",
		},
		{
			nombre:   "imagen sin pie no aporta texto",
			mensaje:  &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}},
			esperado: "",
		},
		{
			nombre:   "mensaje vacio",
			mensaje:  &waE2E.Message{},
			esperado: "",
		},
	}

	for _, c := range casos {
		if got := textoDeProto(c.mensaje); got != c.esperado {
			t.Errorf("%s: %q, queria %q", c.nombre, got, c.esperado)
		}
	}
}

func TestTextoDeProtoNilNoRompe(t *testing.T) {
	if got := textoDeProto(nil); got != "" {
		t.Errorf("nil deberia dar vacio, dio %q", got)
	}
}
