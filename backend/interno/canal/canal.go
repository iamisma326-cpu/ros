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

type TipoEvento string

const (
	EventoMensaje       TipoEvento = "mensaje"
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
