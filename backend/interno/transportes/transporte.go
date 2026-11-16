// transporte: lo que el resto del backend sabe de whatsapp.
// hay dos implementaciones (whatsmeow y meta) y el resto no debe distinguirlas.
//
// los tipos de verdad viven en interno/canal, que no importa whatsmeow. aqui
// solo se reexportan para no obligar a cambiar todos los usos de golpe.
package transportes

import "crm-wa/backend/interno/canal"

type (
	Evento                = canal.Evento
	TipoEvento            = canal.TipoEvento
	Transporte            = canal.Transporte
	Estado                = canal.Estado
	BloqueHistorial       = canal.BloqueHistorial
	MapeoLid              = canal.MapeoLid
	ConversacionHistorial = canal.ConversacionHistorial
	MensajeHistorial      = canal.MensajeHistorial
	TipoMedia             = canal.TipoMedia
)

const (
	EventoMensaje       = canal.EventoMensaje
	EventoConectado     = canal.EventoConectado
	EventoDesconectado  = canal.EventoDesconectado
	EventoSesionCerrada = canal.EventoSesionCerrada

	MediaNinguno   = canal.MediaNinguno
	MediaImagen    = canal.MediaImagen
	MediaVideo     = canal.MediaVideo
	MediaAudio     = canal.MediaAudio
	MediaDocumento = canal.MediaDocumento
	MediaSticker   = canal.MediaSticker
)

// ErrNoSePuedeEscribir es un chat donde whatsapp no deja escribir, como un canal.
var ErrNoSePuedeEscribir = canal.ErrNoSePuedeEscribir

// ErrSinConexion lo devuelve el transporte cuando no hay socket con whatsapp.
var (
	ErrSinConexion = canal.ErrSinConexion
	ErrSinMedia    = canal.ErrSinMedia
	ErrSinReaccion = canal.ErrSinReaccion
)
