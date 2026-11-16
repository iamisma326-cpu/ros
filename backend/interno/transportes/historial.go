// traduccion del historial: de los tipos de whatsmeow a structs planos.
//
// esto vive en transportes y no en servicios a proposito. la regla es que
// servicios no importe whatsmeow (criterio de §5.3 del plan): asi se puede
// cambiar de libreria, o de transporte, sin tocar la logica de guardado.
package transportes

import (
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types/events"

	"crm-wa/backend/interno/canal"
)

// ATrozos convierte el evento de whatsmeow en structs planos.
//
// devuelve slice vacio si el evento no trae nada: el llamador no tiene que
// distinguir entre "sin historial" y "historial vacio".
func ATrozos(ev *events.HistorySync) canal.BloqueHistorial {
	if ev == nil || ev.Data == nil {
		return canal.BloqueHistorial{}
	}

	datos := ev.Data
	bloque := canal.BloqueHistorial{
		Tipo:      datos.GetSyncType().String(),
		Progreso:  datos.GetProgress(),
		MapeosLid: make([]canal.MapeoLid, 0, len(datos.GetPhoneNumberToLidMappings())),
	}

	for _, m := range datos.GetPhoneNumberToLidMappings() {
		lid, pn := m.GetLidJID(), m.GetPnJID()
		if lid == "" || pn == "" {
			continue
		}
		bloque.MapeosLid = append(bloque.MapeosLid, canal.MapeoLid{Lid: lid, Pn: pn})
	}

	convos := datos.GetConversations()
	bloque.Conversaciones = make([]canal.ConversacionHistorial, 0, len(convos))

	for _, conv := range convos {
		chatJID := conv.GetID()
		if chatJID == "" {
			continue
		}

		c := canal.ConversacionHistorial{
			ChatJID: chatJID,
			LidJID:  conv.GetLidJID(),
			PnJID:   conv.GetPnJID(),
		}

		for _, envuelto := range conv.GetMessages() {
			if m, ok := mensajeDeHistorial(chatJID, envuelto); ok {
				c.Mensajes = append(c.Mensajes, m)
			}
		}

		bloque.Conversaciones = append(bloque.Conversaciones, c)
	}

	return bloque
}

// mensajeDeHistorial traduce uno. devuelve false si no hay nada que guardar.
func mensajeDeHistorial(chatJID string, envuelto *waHistorySync.HistorySyncMsg) (canal.MensajeHistorial, bool) {
	info := envuelto.GetMessage()
	if info == nil || info.GetMessage() == nil {
		return canal.MensajeHistorial{}, false
	}

	clave := info.GetKey()
	if clave == nil || clave.GetID() == "" {
		return canal.MensajeHistorial{}, false
	}

	texto := textoDeProto(info.GetMessage())
	if texto == "" {
		// sin media, un historial de solo imagen no tiene nada que guardar
		return canal.MensajeHistorial{}, false
	}

	// el autor viene en Participant solo en grupos. en un chat directo el
	// autor es el otro; en los propios queda vacio igual que en el camino en
	// vivo, para que la vista no invente un remitente.
	autor := clave.GetParticipant()
	if autor == "" && !clave.GetFromMe() {
		autor = chatJID
	}

	return canal.MensajeHistorial{
		MsgID:    clave.GetID(),
		AutorJID: autor,
		DesdeMi:  clave.GetFromMe(),
		// el timestamp viene en segundos unix, no en milisegundos
		Momento: time.Unix(int64(info.GetMessageTimestamp()), 0).UTC(),
		Texto:   texto,
	}, true
}

// textoDeProto saca el texto del mensaje del historial. el evento en vivo
// tiene su propia version en conversion.go.
func textoDeProto(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	if t := m.GetConversation(); t != "" {
		return t
	}
	if t := m.GetExtendedTextMessage().GetText(); t != "" {
		return t
	}
	if t := m.GetImageMessage().GetCaption(); t != "" {
		return t
	}
	if t := m.GetVideoMessage().GetCaption(); t != "" {
		return t
	}
	if t := m.GetDocumentMessage().GetCaption(); t != "" {
		return t
	}
	return ""
}
