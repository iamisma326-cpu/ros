// transporte: lo que el resto del backend sabe de whatsapp.
// hay dos implementaciones (whatsmeow y meta) y el resto no debe distinguirlas.
package canal

import (
	"context"
	"errors"
	"time"
)

// Evento es lo unico que sale del transporte hacia los servicios.
type Evento struct {
	Tipo      TipoEvento
	MensajeID string
	ChatJID   string
	AutorJID  string
	DesdeMi   bool
	Texto     string

	// media. si MediaTipo viene vacio, el mensaje no trae adjunto.
	// Texto y Media pueden venir juntos: una foto con pie trae los dos.
	MediaTipo   TipoMedia
	MediaMIME   string
	MediaNombre string
	// MediaTamano es lo que dice el proto, sin descargar nada. sirve para
	// descartar archivos enormes antes de bajarlos
	MediaTamano int64
}

// TipoMedia clasifica el adjunto. se usa para elegir que se puede mostrar en
// el navegador y que se ofrece como descarga.
type TipoMedia string

const (
	MediaNinguno   TipoMedia = ""
	MediaImagen    TipoMedia = "imagen"
	MediaVideo     TipoMedia = "video"
	MediaAudio     TipoMedia = "audio"
	MediaDocumento TipoMedia = "documento"
	MediaSticker   TipoMedia = "sticker"
)

// TieneMedia dice si hay algo que descargar.
func (e Evento) TieneMedia() bool { return e.MediaTipo != MediaNinguno }

type TipoEvento string

const (
	EventoMensaje       TipoEvento = "mensaje"
	EventoConectado     TipoEvento = "conectado"
	EventoDesconectado  TipoEvento = "desconectado"
	EventoSesionCerrada TipoEvento = "sesion_cerrada"
)

// Transporte abstrae el canal. Arrancar no bloquea: devuelve cuando el
// socket esta en marcha, no cuando WhatsApp responde.
type Transporte interface {
	// Arrancar conecta y empieza a emitir eventos por el canal.
	Arrancar(ctx context.Context) error
	// Detener cierra la conexion de forma ordenada.
	Detener(ctx context.Context) error
	// Eventos devuelve el canal de salida. Se cierra al detener.
	Eventos() <-chan Evento
	// Enviar manda un mensaje de texto a un chat.
	Enviar(ctx context.Context, chatJID, texto string) (string, error)
	// Estado dice si hay sesion vinculada y si el socket esta vivo.
	Estado() Estado
	// NombreChat devuelve el nombre visible de un chat. Para grupos y canales
	// lo pregunta a whatsapp; para personas devuelve "" y se resuelve en la
	// base, que es gratis. Un transporte sin soporte devuelve "".
	NombreChat(ctx context.Context, jid string) (string, error)
	// Reaccionar pone un emoji como reaccion a un mensaje concreto. Es la forma
	// de acusar recibo sin escribir; vacio quita la reaccion.
	Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error
	// DescargarMedia baja los bytes de un adjunto ya guardado. Se llama a
	// demanda, cuando el usuario abre la foto, no al recibirla: una imagen que
	// nadie mira no debe ocupar espacio. Un transporte sin soporte devuelve
	// ErrSinMedia.
	DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error)
}

type Estado struct {
	Vinculado   bool
	Conectado   bool
	Numero      string
	UltimoError string
}

// Desvinculable es un transporte que puede cerrar la sesion desde el servidor.
// no todos pueden: la api de meta no tiene sesion que cerrar. el controlador
// de canales lo comprueba con esta interfaz en vez de importar transportes.
type Desvinculable interface {
	Desvincular(ctx context.Context) error
}

// Vinculable es un transporte que vincula por QR y que, por tanto, puede
// cortar una vinculacion en curso (al cerrar el dialogo o al desconectar).
// sin esto el bucle del QR sigue emitiendo codigos que ya nadie mira y deja
// el socket conectado sin sesion, que es lo que rompe el intento siguiente.
type Vinculable interface {
	DetenerVinculacion()
}

// ErrNoSePuedeEscribir es un chat donde whatsapp no deja escribir, como un
// canal: solo publican los administradores.
var ErrNoSePuedeEscribir = errors.New("no se puede escribir en este chat")

// ErrSinConexion lo devuelve el transporte cuando no hay socket con whatsapp.
var ErrSinConexion = errors.New("whatsapp sin conexion")

// ErrSinReaccion lo devuelve un transporte que no sabe reaccionar.
var ErrSinReaccion = errors.New("este transporte no reacciona a mensajes")

// EnviadorDeArchivos es un transporte que sabe mandar archivos. No todos: la
// cloud api de meta necesita subir antes a /media y un transporte de prueba no
// tiene a donde. La herramienta share_file comprueba esta interfaz en vez de
// exigir el metodo a todo Transporte (que romperia los dobles de test).
type EnviadorDeArchivos interface {
	EnviarArchivo(ctx context.Context, chatJID, nombre, mime string, datos []byte, pie string) (string, error)
}

// ErrSinArchivos lo devuelve un transporte que no sabe mandar archivos.
var ErrSinArchivos = errors.New("este transporte no envia archivos")

// ErrSinMedia lo devuelve un adjunto que ya no se puede bajar: el transporte
// no lo soporta (meta necesita el media id) o el mensaje se salio de la cache
// en memoria. el texto es neutro a proposito, porque quien envuelve el error
// sabe cual de los dos casos es y lo añade.
var ErrSinMedia = errors.New("el adjunto ya no se puede bajar")

// BloqueHistorial es un HistorySync ya traducido a structs planos. Vive aqui,
// con la interfaz, porque es lo que el transporte entrega y lo que los
// servicios consumen; ninguno de los dos ve whatsmeow.
type BloqueHistorial struct {
	Tipo           string
	Progreso       uint32
	Conversaciones []ConversacionHistorial
	MapeosLid      []MapeoLid
}

// MapeoLid empareja un LID con su numero de telefono.
type MapeoLid struct {
	Lid string
	Pn  string
}

// ConversacionHistorial es un chat dentro del bloque.
type ConversacionHistorial struct {
	ChatJID  string
	LidJID   string
	PnJID    string
	Mensajes []MensajeHistorial
}

// MensajeHistorial es un mensaje suelto del bloque, ya con lo unico que
// interesa: quien, cuando, que dice.
type MensajeHistorial struct {
	MsgID    string
	AutorJID string
	DesdeMi  bool
	Momento  time.Time
	Texto    string
}
