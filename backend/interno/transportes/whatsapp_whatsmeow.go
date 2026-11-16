// transporte sobre whatsmeow. es la implementacion real del socket de whatsapp.
//
// dos detalles que costaron depurarlos en la sonda (§13 del plan):
//   - el driver tiene que ser pgx: lib/pq rompe las sentencias preparadas
//     contra el pooler de Neon con un 08P01
//   - los mensajes llegan con LID, no con numero de telefono; SenderAlt trae
//     el numero real cuando lo hay
package transportes

import (
	"context"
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

// registrar el driver pgx como "pgx" para database/sql
var _ = stdlib.GetDefaultDriver

type WhatsAppWhatsmeow struct {
	urlBaseDatos string
	nombreSesion string
	aliasDisp    string

	almacen   *sqlstore.Container
	cliente   *whatsmeow.Client
	salida    chan Evento
	guardarQR func(string) error

	// alHistorial se llama desde su propia goroutine: un bloque de historial
	// puede traer miles de mensajes y no debe frenar los mensajes en vivo
	alHistorial func(*events.HistorySync)

	// para bajar un adjunto hay que tener el proto del mensaje, que whatsapp
	// no vuelve a mandar. se guardan los ultimos para poder descargar la
	// foto cuando el usuario la abre (que es cuando se pide, no al llegar).
	//
	// es un limite a proposito: sin el, la memoria crece sin techo en un
	// proceso que lleva semanas levantado. si un media ya no esta en cache,
	// DescargarMedia devuelve ErrSinMedia y la interfaz lo dice.
	protos      map[string]*waE2E.Message
	ordenProtos []string

	mu        sync.RWMutex
	estado    Estado
	arrancado bool
}

// NuevaWhatsmeow prepara el transporte. No conecta todavia: eso es Arrancar.
// guardarQR recibe el codigo del QR; el controlador lo guarda como PNG.
func NuevaWhatsmeow(urlBaseDatos, nombreSesion, aliasDisp string, guardarQR func(string) error) *WhatsAppWhatsmeow {
	return &WhatsAppWhatsmeow{
		urlBaseDatos: urlBaseDatos,
		nombreSesion: nombreSesion,
		aliasDisp:    aliasDisp,
		salida:       make(chan Evento, 256),
		guardarQR:    guardarQR,
		protos:       make(map[string]*waE2E.Message, limiteProtos),
	}
}

// Arrancar abre el almacen y conecta si ya hay sesion. Si no la hay, deja el
// transporte listo para vincular con PedirQR.
func (w *WhatsAppWhatsmeow) Arrancar(ctx context.Context) error {
	log := waLog.Stdout("whatsmeow", "INFO", true)

	// sqlstore crea las tablas whatsmeow_* la primera vez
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
		// sin sesion no se puede conectar; el QR lo pide el usuario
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

// PedirQR emite codigos de vinculacion hasta que alguien los escanee.
func (w *WhatsAppWhatsmeow) PedirQR(ctx context.Context) error {
	if w.cliente == nil {
		return errors.New("el transporte no esta arrancado")
	}
	if w.cliente.IsLoggedIn() {
		return errors.New("ya hay una sesion vinculada")
	}

	codigos, err := w.cliente.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("GetQRChannel: %w", err)
	}

	if err := w.cliente.Connect(); err != nil {
		return fmt.Errorf("Connect para vincular: %w", err)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case item, vivo := <-codigos:
				if !vivo {
					return
				}
				switch item.Event {
				case "code":
					if w.guardarQR != nil {
						if err := w.guardarQR(item.Code); err != nil {
							slog.Error("no pude guardar el QR", "error", err)
						}
					}
				case "success":
					slog.Info("whatsapp vinculado")
					w.mu.Lock()
					w.estado.Vinculado = true
					if w.cliente.Store.ID != nil {
						w.estado.Numero = w.cliente.Store.ID.User
					}
					w.mu.Unlock()
				case "error":
					slog.Error("fallo la vinculacion", "error", item.Error)
					w.emitir(Evento{Tipo: EventoSesionCerrada})
					return
				}
			}
		}
	}()

	return nil
}

// Detener cierra el socket. El almacen no se cierra: es de database/sql.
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

// Enviar manda texto. Devuelve el id que asigna whatsapp.
func (w *WhatsAppWhatsmeow) Enviar(ctx context.Context, chatJID, texto string) (string, error) {
	if w.cliente == nil || !w.cliente.IsConnected() {
		return "", errors.New("whatsapp no esta conectado")
	}

	// un canal no admite mensajes de cualquiera: whatsapp lo rechaza con 401.
	// se dice antes de intentarlo, para no gastar una llamada al modelo en
	// algo que no puede funcionar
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

// EnviarArchivo sube el archivo cifrado a los servidores de whatsapp y manda
// un mensaje de documento (o de imagen si el mime lo es, para que se vea la
// miniatura). El límite real de whatsapp ronda los 100 MB: se corta antes.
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
	clase := whatsmeow.MediaDocument
	if esImagen {
		clase = whatsmeow.MediaImage
	}

	subido, err := w.cliente.Upload(ctx, datos, clase)
	if err != nil {
		return "", fmt.Errorf("no pude subir el archivo: %w", err)
	}

	if nombre == "" {
		nombre = "archivo"
	}
	msg := &waE2E.Message{}
	if esImagen {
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
	} else {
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

// Reaccionar pone un emoji a un mensaje. whatsapp lo modela como un mensaje
// propio que apunta a otro, asi que necesita el jid del chat y el id original.
func (w *WhatsAppWhatsmeow) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	if w.cliente == nil || !w.cliente.IsConnected() {
		return ErrSinConexion
	}

	destino, err := types.ParseJID(chatJID)
	if err != nil {
		return fmt.Errorf("jid invalido %q: %w", chatJID, err)
	}

	// el remitente de la reaccion es uno mismo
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

// Desvincular cierra la sesion en whatsapp (equivale a "cerrar sesion" en el
// telefono). se usa cuando el dueno desconecta el canal desde la interfaz.
func (w *WhatsAppWhatsmeow) Desvincular(ctx context.Context) error {
	if w.cliente == nil {
		return nil
	}
	return w.cliente.Logout(ctx)
}

func (w *WhatsAppWhatsmeow) emitir(ev Evento) {
	select {
	case w.salida <- ev:
	default:
		// si el consumidor no da abasto es mejor perder un evento que bloquear el socket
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

	case *events.HistorySync:
		// el historial puede traer miles de mensajes: no pasa por el canal de
		// eventos, que es para novedades en vivo. se entrega por su propio
		// gancho para que quien lo consuma lo haga a su ritmo.
		if w.alHistorial != nil {
			go w.alHistorial(v)
		}
	}
}

// aEvento traduce un mensaje de whatsmeow al tipo propio.
func (w *WhatsAppWhatsmeow) aEvento(m *events.Message) Evento {
	autor := m.Info.Sender.User
	// los mensajes llegan con LID; SenderAlt trae el numero real, pero sólo
	// en los mensajes entrantes. En los propios (@lid) no viene, así que se
	// queda el LID y se resuelve al leer contra whatsmeow_lid_map.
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

	// el adjunto se anota aqui pero NO se descarga: eso se hace a demanda
	tipo, mime, nombre, tamano := mediaDe(m.Message)
	ev.MediaTipo, ev.MediaMIME, ev.MediaNombre, ev.MediaTamano = tipo, mime, nombre, tamano

	if tipo != MediaNinguno {
		w.guardarProto(ev.MensajeID, m.Message)
	}

	return ev
}

// textoDe saca el texto del mensaje. whatsapp lo guarda en sitios distintos
// segun el tipo, y los de solo texto son la mayoria en un CRM personal.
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

// esperarConexion ayuda a los tests y al arranque: espera a que el socket
// este vivo sin bloquear para siempre.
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

// AlHistorial registra quien recibe los bloques de historial. Se llama desde
// otra goroutine, asi que el consumidor debe ser seguro en concurrencia.
func (w *WhatsAppWhatsmeow) AlHistorial(f func(*events.HistorySync)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.alHistorial = f
}

// NombreChat pregunta a whatsapp como se llama un grupo o un canal. Las
// personas no pasan por aqui: su nombre esta en whatsmeow_contacts y no
// merece una ida al servidor. Devuelve "" si whatsapp no contesta, para que
// quien llame se quede con el jid y no rompa el alta del mensaje.
func (w *WhatsAppWhatsmeow) NombreChat(ctx context.Context, chatJID string) (string, error) {
	w.mu.RLock()
	cliente := w.cliente
	w.mu.RUnlock()

	if cliente == nil || !cliente.IsConnected() {
		return "", ErrSinConexion
	}

	destino, err := types.ParseJID(chatJID)
	if err != nil {
		return "", nil // jid raro: no es un fallo del mensaje
	}

	// solo grupos y canales necesitan preguntar; el resto sale de la base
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

// PedirHistorial pide al telefono los mensajes anteriores a uno conocido.
// esta es la unica forma de traer el pasado. La respuesta llega como
// HistorySync de tipo ON_DEMAND, por el mismo gancho.
func (w *WhatsAppWhatsmeow) PedirHistorial(ctx context.Context, chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error {
	w.mu.RLock()
	cliente := w.cliente
	w.mu.RUnlock()

	if cliente == nil || !cliente.IsConnected() {
		return ErrSinConexion
	}
	if cuantos <= 0 || cuantos > 50 {
		cuantos = 50 // mas de 50 lo rechaza el servidor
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
