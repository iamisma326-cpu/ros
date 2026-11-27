package canal

import (
	"context"
	"errors"
	"time"
)

type Evento struct {
	Tipo      TipoEvento
	MensajeID string
	ChatJID   string
	AutorJID  string
	DesdeMi   bool
	Texto     string

	MediaTipo   TipoMedia
	MediaMIME   string
	MediaNombre string
	MediaTamano int64

	// Estado de entrega, solo en los eventos EventoEstado: WhatsApp avisa por
	// separado de que un mensaje ya salio nuestro llego y se leyo.
	Estado      string
	EstadoError string
}

type TipoMedia string

const (
	MediaNinguno   TipoMedia = ""
	MediaImagen    TipoMedia = "imagen"
	MediaVideo     TipoMedia = "video"
	MediaAudio     TipoMedia = "audio"
	MediaDocumento TipoMedia = "documento"
	MediaSticker   TipoMedia = "sticker"
)

func (e Evento) TieneMedia() bool { return e.MediaTipo != MediaNinguno }

// EstadosDeMensaje es el mismo vocabulario cerrado del CHECK de la 0028. Si se
// agrega uno aqui y no alla, el mensaje no se guarda; a proposito: el estado de
// entrega existe para poder contarlo en un reporte, no para guardar texto libre.
const (
	EstadoPendiente = "pendiente"
	EstadoEnviado   = "enviado"
	EstadoEntregado = "entregado"
	EstadoLeido     = "leido"
	EstadoRecibido  = "recibido"
	EstadoFallido   = "fallido"
)

type TipoEvento string

const (
	EventoMensaje       TipoEvento = "mensaje"
	EventoEstado        TipoEvento = "estado"
	EventoConectado     TipoEvento = "conectado"
	EventoDesconectado  TipoEvento = "desconectado"
	EventoSesionCerrada TipoEvento = "sesion_cerrada"
)

type Transporte interface {
	Arrancar(ctx context.Context) error
	Detener(ctx context.Context) error
	Eventos() <-chan Evento
	Enviar(ctx context.Context, chatJID, texto string) (string, error)
	Estado() Estado
	NombreChat(ctx context.Context, jid string) (string, error)
	Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error
	DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error)
}

type Estado struct {
	Vinculado   bool
	Conectado   bool
	Numero      string
	UltimoError string
}

type Desvinculable interface {
	Desvincular(ctx context.Context) error
}

type Vinculable interface {
	DetenerVinculacion()
}

var ErrNoSePuedeEscribir = errors.New("no se puede escribir en este chat")

var ErrSinConexion = errors.New("whatsapp sin conexion")

var ErrSinReaccion = errors.New("este transporte no reacciona a mensajes")

type EnviadorDeArchivos interface {
	EnviarArchivo(ctx context.Context, chatJID, nombre, mime string, datos []byte, pie string) (string, error)
}

var ErrSinArchivos = errors.New("este transporte no envia archivos")

var ErrSinMedia = errors.New("el adjunto ya no se puede bajar")

type BloqueHistorial struct {
	Tipo           string
	Progreso       uint32
	Conversaciones []ConversacionHistorial
	MapeosLid      []MapeoLid
}

type MapeoLid struct {
	Lid string
	Pn  string
}

type ConversacionHistorial struct {
	ChatJID  string
	LidJID   string
	PnJID    string
	Mensajes []MensajeHistorial
}

type MensajeHistorial struct {
	MsgID    string
	AutorJID string
	DesdeMi  bool
	Momento  time.Time
	Texto    string
}

// EnviadorDePlantillas lo implementan los canales que tienen plantillas
// aprobadas (Meta). WhatsApp por QR y Telegram no: en ellos una plantilla se
// manda como texto ya renderizado.
type EnviadorDePlantillas interface {
	EnviarPlantilla(ctx context.Context, chatJID, nombre, idioma string, variables []string) (string, error)
}
