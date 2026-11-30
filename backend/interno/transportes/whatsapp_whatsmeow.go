package transportes

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

var _ = stdlib.GetDefaultDriver

const margenDeCierreSesion = 8 * time.Second

type WhatsAppWhatsmeow struct {
	urlBaseDatos string
	nombreSesion string
	aliasDisp    string

	almacen   *sqlstore.Container
	cliente   *whatsmeow.Client
	salida    chan Evento
	guardarQR func(string, time.Duration) error

	alHistorial func(*events.HistorySync)

	protos      map[string]*waE2E.Message
	ordenProtos []string

	mu        sync.RWMutex
	estado    Estado
	arrancado bool

	log        waLog.Logger
	cancelarQR context.CancelFunc
}

func NuevaWhatsmeow(urlBaseDatos, nombreSesion, aliasDisp string, guardarQR func(string, time.Duration) error) *WhatsAppWhatsmeow {
	return &WhatsAppWhatsmeow{
		urlBaseDatos: urlBaseDatos,
		nombreSesion: nombreSesion,
		aliasDisp:    aliasDisp,
		salida:       make(chan Evento, 256),
		guardarQR:    guardarQR,
		protos:       make(map[string]*waE2E.Message, limiteProtos),
	}
}

func (w *WhatsAppWhatsmeow) Arrancar(ctx context.Context) error {
	log := waLog.Stdout("whatsmeow", "INFO", true)
	w.log = log

	almacen, err := sqlstore.New(ctx, "pgx", w.urlBaseDatos, log)
	if err != nil {
		return fmt.Errorf("sqlstore: %w", err)
	}
	w.almacen = almacen

	dispositivo, err := almacen.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("GetFirstDevice: %w", err)
	}

	w.cliente = whatsmeow.NewClient(dispositivo, log)
	w.cliente.AddEventHandler(w.procesarEvento)

	w.mu.Lock()
	w.estado.Vinculado = dispositivo.ID != nil
	if dispositivo.ID != nil {
		w.estado.Numero = dispositivo.ID.User
	}
	w.mu.Unlock()

	if dispositivo.ID == nil {
		slog.Info("whatsapp sin sesion vinculada")
		return nil
	}

	if err := w.cliente.Connect(); err != nil {
		return fmt.Errorf("Connect: %w", err)
	}

	w.mu.Lock()
	w.arrancado = true
	w.mu.Unlock()

	slog.Info("whatsapp conectado", "numero", dispositivo.ID.User)
	return nil
}

func (w *WhatsAppWhatsmeow) PedirQR(ctx context.Context) error {
	if w.cliente == nil {
		return errors.New("el transporte no esta arrancado")
	}
	if w.cliente.IsLoggedIn() {
		return nil
	}

	w.mu.RLock()
	enCurso := w.cancelarQR != nil
	w.mu.RUnlock()
	if enCurso {
		return nil
	}

	if w.cliente.IsConnected() {
		w.cliente.Disconnect()
	}

	ctxQR, cancelar := context.WithCancel(ctx)
	codigos, err := w.cliente.GetQRChannel(ctxQR)
	if err != nil {
		cancelar()
		if errors.Is(err, whatsmeow.ErrQRStoreContainsID) ||
			errors.Is(err, whatsmeow.ErrQRAlreadyConnected) {
			return nil
		}
		return fmt.Errorf("GetQRChannel: %w", err)
	}

	w.mu.Lock()
	w.cancelarQR = cancelar
	w.mu.Unlock()

	if err := w.cliente.Connect(); err != nil {
		cancelar()
		w.mu.Lock()
		w.cancelarQR = nil
		w.mu.Unlock()
		return fmt.Errorf("Connect para vincular: %w", err)
	}

	go w.escucharQR(codigos, cancelar)
	return nil
}

func (w *WhatsAppWhatsmeow) escucharQR(codigos <-chan whatsmeow.QRChannelItem, cancelar context.CancelFunc) {
	defer func() {
		cancelar()
		w.mu.Lock()
		w.cancelarQR = nil
		w.mu.Unlock()
	}()

	for item := range codigos {
		switch item.Event {
		case "code":
			w.mu.Lock()
			w.estado.UltimoError = ""
			w.mu.Unlock()
			if w.guardarQR != nil {
				if err := w.guardarQR(item.Code, item.Timeout); err != nil {
					slog.Error("no pude guardar el QR", "error", err)
				}
			}

		case "success":
			slog.Info("whatsapp vinculado")
			w.mu.Lock()
			w.estado.Vinculado = true
			w.estado.Conectado = w.cliente != nil && w.cliente.IsConnected()
			w.estado.UltimoError = ""
			if w.cliente != nil && w.cliente.Store.ID != nil {
				w.estado.Numero = w.cliente.Store.ID.User
			}
			w.mu.Unlock()
			w.emitir(Evento{Tipo: EventoConectado})

		case "error":
			mensaje := "no se pudo vincular"
			if item.Error != nil {
				mensaje = "no se pudo vincular: " + item.Error.Error()
				slog.Error("fallo la vinculacion", "error", item.Error)
			}
			w.mu.Lock()
			w.estado.UltimoError = mensaje
			w.mu.Unlock()
			w.emitir(Evento{Tipo: EventoSesionCerrada})

		case "timeout", "err-unexpected-state", "err-client-outdated", "err-scanned-without-multidevice":
			slog.Warn("vinculacion sin completar", "motivo", item.Event)
		}
	}
}

func (w *WhatsAppWhatsmeow) DetenerVinculacion() {
	w.mu.Lock()
	cancelar := w.cancelarQR
	w.cancelarQR = nil
	cliente := w.cliente
	w.mu.Unlock()

	if cliente != nil && !cliente.IsLoggedIn() && cliente.IsConnected() {
		cliente.Disconnect()
	}
	if cancelar != nil {
		cancelar()
	}
}

func (w *WhatsAppWhatsmeow) Detener(_ context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cliente != nil {
		w.cliente.Disconnect()
	}
	if w.arrancado {
		close(w.salida)
		w.arrancado = false
	}
	return nil
}

func (w *WhatsAppWhatsmeow) Eventos() <-chan Evento { return w.salida }

func (w *WhatsAppWhatsmeow) Enviar(ctx context.Context, chatJID, texto string) (string, error) {
	if w.cliente == nil || !w.cliente.IsConnected() {
		return "", errors.New("whatsapp no esta conectado")
	}

	if strings.HasSuffix(chatJID, "@newsletter") {
		return "", ErrNoSePuedeEscribir
	}

	destino, err := types.ParseJID(chatJID)
	if err != nil {
		return "", fmt.Errorf("jid invalido %q: %w", chatJID, err)
	}

	resp, err := w.cliente.SendMessage(ctx, destino, &waE2E.Message{
		Conversation: &texto,
	})
	if err != nil {
		return "", fmt.Errorf("SendMessage: %w", err)
	}

	return resp.ID, nil
}

func (w *WhatsAppWhatsmeow) EnviarArchivo(ctx context.Context, chatJID, nombre, mime string, datos []byte, pie string) (string, error) {
	if w.cliente == nil || !w.cliente.IsConnected() {
		return "", ErrSinConexion
	}
	if strings.HasSuffix(chatJID, "@newsletter") {
		return "", ErrNoSePuedeEscribir
	}
	if len(datos) == 0 {
		return "", errors.New("el archivo esta vacio")
	}
	if len(datos) > 100<<20 {
		return "", errors.New("el archivo pasa de 100 MB; whatsapp no lo acepta")
	}

	destino, err := types.ParseJID(chatJID)
	if err != nil {
		return "", fmt.Errorf("jid invalido %q: %w", chatJID, err)
	}

	esImagen := strings.HasPrefix(mime, "image/")
	esAudio := strings.HasPrefix(mime, "audio/")
	clase := whatsmeow.MediaDocument
	switch {
	case esImagen:
		clase = whatsmeow.MediaImage
	case esAudio:
		clase = whatsmeow.MediaAudio
	}

	subido, err := w.cliente.Upload(ctx, datos, clase)
	if err != nil {
		return "", fmt.Errorf("no pude subir el archivo: %w", err)
	}

	if nombre == "" {
		nombre = "archivo"
	}
	msg := &waE2E.Message{}
	switch {
	case esImagen:
		msg.ImageMessage = &waE2E.ImageMessage{
			Caption:       proto.String(pie),
			Mimetype:      proto.String(mime),
			URL:           proto.String(subido.URL),
			DirectPath:    proto.String(subido.DirectPath),
			MediaKey:      subido.MediaKey,
			FileEncSHA256: subido.FileEncSHA256,
			FileSHA256:    subido.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(datos))),
		}
	case esAudio:
		msg.AudioMessage = &waE2E.AudioMessage{
			Mimetype:      proto.String(mime),
			URL:           proto.String(subido.URL),
			DirectPath:    proto.String(subido.DirectPath),
			MediaKey:      subido.MediaKey,
			FileEncSHA256: subido.FileEncSHA256,
			FileSHA256:    subido.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(datos))),
			Seconds:       proto.Uint32(segundosDeOgg(datos)),
			PTT:           proto.Bool(true),
		}
	default:
		msg.DocumentMessage = &waE2E.DocumentMessage{
			Title:         proto.String(nombre),
			FileName:      proto.String(nombre),
			Caption:       proto.String(pie),
			Mimetype:      proto.String(mime),
			URL:           proto.String(subido.URL),
			DirectPath:    proto.String(subido.DirectPath),
			MediaKey:      subido.MediaKey,
			FileEncSHA256: subido.FileEncSHA256,
			FileSHA256:    subido.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(datos))),
		}
	}

	resp, err := w.cliente.SendMessage(ctx, destino, msg)
	if err != nil {
		return "", fmt.Errorf("SendMessage(archivo): %w", err)
	}
	return resp.ID, nil
}

// segundosDeOgg saca la duración del último granule de un Ogg/Opus. Si el
// archivo no es Ogg devuelve 0 y WhatsApp lo reproduce igual.
func segundosDeOgg(datos []byte) uint32 {
	var muestras uint64
	for i := 0; i+27 <= len(datos); {
		if string(datos[i:i+4]) != "OggS" {
			break
		}
		granule := binary.LittleEndian.Uint64(datos[i+6 : i+14])
		if granule != ^uint64(0) && granule > muestras {
			muestras = granule
		}
		segmentos := int(datos[i+26])
		if i+27+segmentos > len(datos) {
			break
		}
		cuerpo := 0
		for j := 0; j < segmentos; j++ {
			cuerpo += int(datos[i+27+j])
		}
		if i+27+segmentos+cuerpo > len(datos) {
			break
		}
		i += 27 + segmentos + cuerpo
	}
	if muestras == 0 {
		return 0
	}
	segundos := muestras / 48000
	if segundos > uint64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(segundos)
}

func (w *WhatsAppWhatsmeow) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	if w.cliente == nil || !w.cliente.IsConnected() {
		return ErrSinConexion
	}

	destino, err := types.ParseJID(chatJID)
	if err != nil {
		return fmt.Errorf("jid invalido %q: %w", chatJID, err)
	}

	yo := w.cliente.Store.ID
	if yo == nil {
		return errors.New("no se cual es mi propio jid")
	}

	reaccion := w.cliente.BuildReaction(destino, *yo, types.MessageID(msgID), emoji)
	if _, err := w.cliente.SendMessage(ctx, destino, reaccion); err != nil {
		return fmt.Errorf("no pude reaccionar: %w", err)
	}
	return nil
}

func (w *WhatsAppWhatsmeow) Estado() Estado {
	w.mu.RLock()
	defer w.mu.RUnlock()

	e := w.estado
	if w.cliente != nil {
		e.Conectado = w.cliente.IsConnected()
		e.Vinculado = w.cliente.IsLoggedIn()
	}
	return e
}

func (w *WhatsAppWhatsmeow) Desvincular(ctx context.Context) error {
	ctx, cancelar := context.WithTimeout(context.WithoutCancel(ctx), margenDeCierreSesion)
	defer cancelar()

	w.DetenerVinculacion()

	w.mu.RLock()
	cliente := w.cliente
	w.mu.RUnlock()
	if cliente == nil {
		return nil
	}

	if cliente.IsLoggedIn() {
		if err := cliente.Logout(ctx); err != nil && !errors.Is(err, whatsmeow.ErrNotLoggedIn) {
			if errors.Is(err, context.DeadlineExceeded) {
				slog.Warn("whatsapp no confirmo el cierre de sesion a tiempo",
					"margen", margenDeCierreSesion)
			} else {
				slog.Warn("whatsapp no confirmo el cierre de sesion", "error", err)
			}
			if borrado := cliente.Store.Delete(ctx); borrado != nil {
				slog.Warn("no pude borrar la sesion local", "error", borrado)
			}
			cliente.Disconnect()
		}
	} else {
		cliente.Disconnect()
	}

	return w.rearmar()
}

func (w *WhatsAppWhatsmeow) rearmar() error {
	if w.almacen == nil {
		return nil
	}
	dispositivo, err := w.almacen.GetFirstDevice(context.Background())
	if err != nil {
		return fmt.Errorf("GetFirstDevice: %w", err)
	}

	registro := w.log
	if registro == nil {
		registro = waLog.Stdout("whatsmeow", "INFO", true)
	}
	cliente := whatsmeow.NewClient(dispositivo, registro)
	cliente.AddEventHandler(w.procesarEvento)

	w.mu.Lock()
	w.cliente = cliente
	w.estado = Estado{}
	if dispositivo.ID != nil {
		w.estado.Vinculado = true
		w.estado.Numero = dispositivo.ID.User
	}
	w.mu.Unlock()

	if dispositivo.ID != nil {
		if err := cliente.Connect(); err != nil {
			return fmt.Errorf("Connect tras rearmar: %w", err)
		}
	}
	return nil
}

func (w *WhatsAppWhatsmeow) emitir(ev Evento) {
	select {
	case w.salida <- ev:
	default:
		slog.Warn("canal de eventos lleno, descarto evento", "tipo", ev.Tipo)
	}
}

func (w *WhatsAppWhatsmeow) procesarEvento(ev any) {
	switch v := ev.(type) {
	case *events.Connected:
		w.mu.Lock()
		w.estado.Conectado = true
		w.estado.UltimoError = ""
		w.mu.Unlock()
		w.emitir(Evento{Tipo: EventoConectado})

	case *events.Disconnected:
		w.mu.Lock()
		w.estado.Conectado = false
		w.mu.Unlock()
		w.emitir(Evento{Tipo: EventoDesconectado})

	case *events.LoggedOut:
		w.mu.Lock()
		w.estado.Vinculado = false
		w.estado.Conectado = false
		w.estado.UltimoError = "sesion cerrada desde el telefono"
		w.mu.Unlock()
		w.emitir(Evento{Tipo: EventoSesionCerrada})

	case *events.Message:
		w.emitir(w.aEvento(v))

	case *events.Receipt:
		for _, ev := range w.aEstados(v) {
			w.emitir(ev)
		}

	case *events.HistorySync:
		if w.alHistorial != nil {
			go w.alHistorial(v)
		}
	}
}

// aEstados traduce un recibo de WhatsApp a eventos de estado.
//
// Un recibo trae varios ids y puede ser de cualquier tipo, incluido "sender"
// (que es el aviso de que llego a MIS otros dispositivos, no al destinatario):
// contar eso como entregado seria mentir en el reporte. Por eso el switch es
// explicito y lo que no se entiende no se emite.
func (w *WhatsAppWhatsmeow) aEstados(r *events.Receipt) []Evento {
	var estado string
	switch r.Type {
	case types.ReceiptTypeDelivered:
		estado = EstadoEntregado
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		estado = EstadoLeido
	case types.ReceiptTypeRetry, types.ReceiptTypeServerError:
		estado = EstadoFallido
	default:
		return nil
	}

	chat := ""
	if !r.Chat.IsEmpty() {
		chat = r.Chat.String()
	}

	salida := make([]Evento, 0, len(r.MessageIDs))
	for _, id := range r.MessageIDs {
		salida = append(salida, Evento{
			Tipo:      EventoEstado,
			MensajeID: string(id),
			ChatJID:   chat,
			Estado:    estado,
		})
	}
	return salida
}

func (w *WhatsAppWhatsmeow) aEvento(m *events.Message) Evento {
	autor := m.Info.Sender.User
	if m.Info.SenderAlt.User != "" {
		autor = m.Info.SenderAlt.User
	}

	ev := Evento{
		Tipo:      EventoMensaje,
		MensajeID: string(m.Info.ID),
		ChatJID:   m.Info.Chat.String(),
		AutorJID:  autor,
		DesdeMi:   m.Info.IsFromMe,
		Texto:     textoDe(m.Message),
	}

	tipo, mime, nombre, tamano := mediaDe(m.Message)
	ev.MediaTipo, ev.MediaMIME, ev.MediaNombre, ev.MediaTamano = tipo, mime, nombre, tamano

	if tipo != MediaNinguno {
		w.guardarProto(ev.MensajeID, m.Message)
	}

	return ev
}

func textoDe(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	if c := m.GetConversation(); c != "" {
		return c
	}
	if e := m.GetExtendedTextMessage(); e != nil {
		return e.GetText()
	}
	if i := m.GetImageMessage(); i != nil {
		return i.GetCaption()
	}
	if v := m.GetVideoMessage(); v != nil {
		return v.GetCaption()
	}
	if d := m.GetDocumentMessage(); d != nil {
		return d.GetCaption()
	}
	return ""
}

func (w *WhatsAppWhatsmeow) esperarConexion(ctx context.Context, limite time.Duration) error {
	corte := time.After(limite)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-corte:
			return errors.New("whatsapp no conecto a tiempo")
		case <-time.After(200 * time.Millisecond):
			if w.cliente != nil && w.cliente.IsConnected() {
				return nil
			}
		}
	}
}

func (w *WhatsAppWhatsmeow) AlHistorial(f func(*events.HistorySync)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.alHistorial = f
}

func (w *WhatsAppWhatsmeow) NombreChat(ctx context.Context, chatJID string) (string, error) {
	w.mu.RLock()
	cliente := w.cliente
	w.mu.RUnlock()

	if cliente == nil || !cliente.IsConnected() {
		return "", ErrSinConexion
	}

	destino, err := types.ParseJID(chatJID)
	if err != nil {
		return "", nil
	}

	switch {
	case destino.Server == types.GroupServer:
		info, err := cliente.GetGroupInfo(ctx, destino)
		if err != nil {
			return "", err
		}
		return info.Name, nil
	case destino.Server == types.NewsletterServer:
		info, err := cliente.GetNewsletterInfo(ctx, destino)
		if err != nil {
			return "", err
		}
		return info.ThreadMeta.Name.Text, nil
	default:
		return "", nil
	}
}

func (w *WhatsAppWhatsmeow) PedirHistorial(ctx context.Context, chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error {
	w.mu.RLock()
	cliente := w.cliente
	w.mu.RUnlock()

	if cliente == nil || !cliente.IsConnected() {
		return ErrSinConexion
	}
	if cuantos <= 0 || cuantos > 50 {
		cuantos = 50
	}

	chat, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}

	peticion := cliente.BuildHistorySyncRequest(&types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, IsFromMe: desdeMi},
		ID:            msgID,
		Timestamp:     momento,
	}, cuantos)

	resp, err := cliente.SendPeerMessage(ctx, peticion)
	if err != nil {
		slog.Warn("el telefono rechazo la peticion de historial", "error", err)
		return err
	}
	slog.Info("peticion de historial enviada",
		"chat", chatJID, "mensaje", msgID, "cuantos", cuantos,
		"id", resp.ID)
	return nil
}
