// conversion: traduce el evento del transporte al modelo guardable.
// aqui se decide que se descarta (estados, recibos) y que entra en la base.
package servicios

import (
	"time"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/modelos"
)

// AEntrada devuelve el mensaje listo para guardar y si merece guardarse.
// escrituras, recibos y mensajes vacios no van a la base.
//
// desde que hay media, un mensaje sin texto **si** se guarda si trae adjunto:
// una foto sin pie antes se perdia para siempre. lo que sigue descartandose es
// un mensaje sin texto y sin adjunto, que no aporta nada.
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

	// una foto con pie trae las dos cosas: el texto va a "texto" y la
	// referencia al archivo a "caption", igual que hace el historial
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

// AMedia construye la fila de wa_media de un evento, si trae adjunto.
//
// no descarga nada: solo guarda la metadata. los bytes se piden despues, cuando
// alguien abre el archivo.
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
