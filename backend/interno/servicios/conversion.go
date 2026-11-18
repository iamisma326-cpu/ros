package servicios

import (
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
)

func AEntrada(ev canal.Evento) (modelos.Mensaje, bool) {
	if ev.Tipo != canal.EventoMensaje {
		return modelos.Mensaje{}, false
	}
	if ev.MensajeID == "" || ev.ChatJID == "" {
		return modelos.Mensaje{}, false
	}
	if ev.Texto == "" && !ev.TieneMedia() {
		return modelos.Mensaje{}, false
	}

	tipo := "texto"
	if ev.TieneMedia() {
		tipo = string(ev.MediaTipo)
	}

	return modelos.Mensaje{
		MsgID:       ev.MensajeID,
		ChatJID:     ev.ChatJID,
		AutorJID:    ev.AutorJID,
		DesdeMi:     ev.DesdeMi,
		Momento:     time.Now().UTC(),
		Tipo:        tipo,
		Texto:       ev.Texto,
		OrigenDatos: "live",
	}, true
}

func AMedia(ev canal.Evento) (modelos.Media, bool) {
	if !ev.TieneMedia() {
		return modelos.Media{}, false
	}
	if ev.MensajeID == "" || ev.ChatJID == "" {
		return modelos.Media{}, false
	}

	return modelos.Media{
		MsgID:   ev.MensajeID,
		ChatJID: ev.ChatJID,
		Tipo:    string(ev.MediaTipo),
		MIME:    ev.MediaMIME,
		Nombre:  ev.MediaNombre,
		Tamano:  ev.MediaTamano,
	}, true
}
