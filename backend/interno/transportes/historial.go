package transportes

import (
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types/events"

	"ros/backend/interno/canal"
)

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
		return canal.MensajeHistorial{}, false
	}

	autor := clave.GetParticipant()
	if autor == "" && !clave.GetFromMe() {
		autor = chatJID
	}

	return canal.MensajeHistorial{
		MsgID:    clave.GetID(),
		AutorJID: autor,
		DesdeMi:  clave.GetFromMe(),
		Momento:  time.Unix(int64(info.GetMessageTimestamp()), 0).UTC(),
		Texto:    texto,
	}, true
}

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
