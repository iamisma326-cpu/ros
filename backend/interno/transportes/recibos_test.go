package transportes

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// El reporte de entrega solo sirve si el recibo se traduce bien. El caso que
// importa es el que se equivoca facil: ReceiptTypeSender es el aviso de que el
// mensaje llego a MIS otros dispositivos, no al destinatario. Contarlo como
// entregado haria que el reporte dijera que el cliente recibio algo que quiza
// nunca vio.
func TestLosRecibosSeTraducenAlVocabularioDelEstado(t *testing.T) {
	w := &WhatsAppWhatsmeow{}
	chat := types.NewJID("51999888777", types.DefaultUserServer)

	casos := []struct {
		tipo     types.ReceiptType
		esperado string
	}{
		{types.ReceiptTypeDelivered, EstadoEntregado},
		{types.ReceiptTypeRead, EstadoLeido},
		{types.ReceiptTypePlayed, EstadoLeido},
		{types.ReceiptTypeRetry, EstadoFallido},
		{types.ReceiptTypeServerError, EstadoFallido},
		{types.ReceiptTypeSender, ""},
		{types.ReceiptTypeReadSelf, ""},
		{types.ReceiptTypeInactive, ""},
	}

	for _, caso := range casos {
		eventos := w.aEstados(&events.Receipt{
			MessageSource: types.MessageSource{Chat: chat},
			MessageIDs:    []types.MessageID{"wamid.1", "wamid.2"},
			Type:          caso.tipo,
		})

		if caso.esperado == "" {
			if len(eventos) != 0 {
				t.Errorf("%s no deberia producir eventos de estado, produjo %d", caso.tipo.GoString(), len(eventos))
			}
			continue
		}
		if len(eventos) != 2 {
			t.Fatalf("%s deberia producir un evento por mensaje, produjo %d", caso.tipo.GoString(), len(eventos))
		}
		if eventos[0].Estado != caso.esperado {
			t.Errorf("%s se tradujo como %q, esperaba %q", caso.tipo.GoString(), eventos[0].Estado, caso.esperado)
		}
		if eventos[0].Tipo != EventoEstado {
			t.Errorf("%s no se marco como EventoEstado sino %q", caso.tipo.GoString(), eventos[0].Tipo)
		}
		if eventos[0].ChatJID != chat.String() {
			t.Errorf("%s perdio el chat: %q", caso.tipo.GoString(), eventos[0].ChatJID)
		}
		if eventos[0].MensajeID != "wamid.1" || eventos[1].MensajeID != "wamid.2" {
			t.Errorf("%s no conservo los ids de los mensajes", caso.tipo.GoString())
		}
	}
}

func TestUnReciboSinChatNoRompeNada(t *testing.T) {
	w := &WhatsAppWhatsmeow{}
	eventos := w.aEstados(&events.Receipt{
		MessageIDs: []types.MessageID{"wamid.solo"},
		Type:       types.ReceiptTypeRead,
	})
	if len(eventos) != 1 {
		t.Fatalf("esperaba un evento, obtuve %d", len(eventos))
	}
	if eventos[0].ChatJID != "" {
		t.Errorf("sin chat el evento deberia salir sin chat, salio %q", eventos[0].ChatJID)
	}
}
