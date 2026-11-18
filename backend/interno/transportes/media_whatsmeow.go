package transportes

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"

	"ros/backend/interno/canal"
)

const limiteProtos = 500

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

func (w *WhatsAppWhatsmeow) protoDe(msgID string) (*waE2E.Message, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	m, ok := w.protos[msgID]
	return m, ok
}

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
