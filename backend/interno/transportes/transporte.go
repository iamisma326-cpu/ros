package transportes

import "ros/backend/interno/canal"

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

var ErrNoSePuedeEscribir = canal.ErrNoSePuedeEscribir

var (
	ErrSinConexion = canal.ErrSinConexion
	ErrSinMedia    = canal.ErrSinMedia
	ErrSinReaccion = canal.ErrSinReaccion
)
