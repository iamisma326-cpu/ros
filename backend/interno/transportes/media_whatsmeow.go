// adjuntos: detectarlos al llegar y bajarlos cuando alguien los abre.
//
// whatsapp cifra cada adjunto con una clave que viene en el propio mensaje, y
// no vuelve a mandar ese mensaje nunca. por eso hay que guardarse el proto si
// se quiere poder descargar despues: sin el, la foto es irrecuperable.
package transportes

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"

	"crm-wa/backend/interno/canal"
)

// limiteProtos es cuantos mensajes con media se recuerdan a la vez. 500 cubre
// de sobra lo que alguien mira en una sesion; el resto se pide abriendo el
// chat, y si ya no esta, la interfaz lo dice en vez de fallar en silencio.
const limiteProtos = 500

// guardarProto apunta el proto para poder descargarlo luego. si se pasa del
// limite, se tira el mas viejo (FIFO): lo reciente es lo que se va a abrir.
func (w *WhatsAppWhatsmeow) guardarProto(msgID string, m *waE2E.Message) {
	if m == nil || msgID == "" {
		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if _, existe := w.protos[msgID]; !existe {
		w.ordenProtos = append(w.ordenProtos, msgID)
	}
	w.protos[msgID] = m

	for len(w.ordenProtos) > limiteProtos {
		viejo := w.ordenProtos[0]
		w.ordenProtos = w.ordenProtos[1:]
		delete(w.protos, viejo)
	}
}

// protoDe saca el proto guardado.
func (w *WhatsAppWhatsmeow) protoDe(msgID string) (*waE2E.Message, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	m, ok := w.protos[msgID]
	return m, ok
}

// mediaDe mira que adjunto trae el mensaje y saca sus datos basicos.
//
// devuelve MediaNinguno si es un mensaje de solo texto. el mime y el tamano
// vienen en el proto, asi que se conocen sin descargar nada.
func mediaDe(m *waE2E.Message) (canal.TipoMedia, string, string, int64) {
	if m == nil {
		return canal.MediaNinguno, "", "", 0
	}

	if i := m.GetImageMessage(); i != nil {
		return canal.MediaImagen, i.GetMimetype(), "", int64(i.GetFileLength())
	}
	if v := m.GetVideoMessage(); v != nil {
		return canal.MediaVideo, v.GetMimetype(), "", int64(v.GetFileLength())
	}
	if a := m.GetAudioMessage(); a != nil {
		return canal.MediaAudio, a.GetMimetype(), "", int64(a.GetFileLength())
	}
	if d := m.GetDocumentMessage(); d != nil {
		return canal.MediaDocumento, d.GetMimetype(), d.GetFileName(), int64(d.GetFileLength())
	}
	if s := m.GetStickerMessage(); s != nil {
		return canal.MediaSticker, s.GetMimetype(), "", int64(s.GetFileLength())
	}
	return canal.MediaNinguno, "", "", 0
}

// parteDescargable devuelve el trozo del mensaje que sabe bajar. whatsmeow
// descarga la sub-mensaje concreta, no el mensaje entero.
func parteDescargable(m *waE2E.Message) whatsmeow.DownloadableMessage {
	if m == nil {
		return nil
	}
	if i := m.GetImageMessage(); i != nil {
		return i
	}
	if v := m.GetVideoMessage(); v != nil {
		return v
	}
	if a := m.GetAudioMessage(); a != nil {
		return a
	}
	if d := m.GetDocumentMessage(); d != nil {
		return d
	}
	if s := m.GetStickerMessage(); s != nil {
		return s
	}
	return nil
}

// DescargarMedia baja los bytes de un adjunto.
//
// necesita el cliente vivo y el proto del mensaje. si el proto ya se salio de
// la cache, devuelve ErrSinMedia: es preferible decir "ya no esta" a devolver
// ceros y que la interfaz muestre una imagen rota.
func (w *WhatsAppWhatsmeow) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	w.mu.RLock()
	cli := w.cliente
	conectado := w.estado.Conectado
	w.mu.RUnlock()

	if cli == nil || !conectado {
		return nil, ErrSinConexion
	}

	proto, ok := w.protoDe(msgID)
	if !ok {
		return nil, fmt.Errorf("%w: el mensaje %s llegó hace demasiado; se reenvía al abrir el chat", ErrSinMedia, msgID)
	}

	parte := parteDescargable(proto)
	if parte == nil {
		return nil, fmt.Errorf("%w: el mensaje %s no trae adjunto", ErrSinMedia, msgID)
	}

	datos, err := cli.Download(ctx, parte)
	if err != nil {
		return nil, fmt.Errorf("whatsapp no me dio el adjunto: %w", err)
	}
	return datos, nil
}
