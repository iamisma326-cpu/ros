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
	EventoEstado        = canal.EventoEstado
	EventoConectado     = canal.EventoConectado
	EventoDesconectado  = canal.EventoDesconectado
	EventoSesionCerrada = canal.EventoSesionCerrada

	MediaNinguno   = canal.MediaNinguno
	MediaImagen    = canal.MediaImagen
	MediaVideo     = canal.MediaVideo
	MediaAudio     = canal.MediaAudio
	MediaDocumento = canal.MediaDocumento
	MediaSticker   = canal.MediaSticker

	EstadoPendiente = canal.EstadoPendiente
	EstadoEnviado   = canal.EstadoEnviado
	EstadoEntregado = canal.EstadoEntregado
	EstadoLeido     = canal.EstadoLeido
	EstadoRecibido  = canal.EstadoRecibido
	EstadoFallido   = canal.EstadoFallido
)

var ErrNoSePuedeEscribir = canal.ErrNoSePuedeEscribir

var (
	ErrSinConexion = canal.ErrSinConexion
	ErrSinMedia    = canal.ErrSinMedia
	ErrSinReaccion = canal.ErrSinReaccion
)
