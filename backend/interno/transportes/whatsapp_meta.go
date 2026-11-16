// transporte de la api oficial de meta (whatsapp business / cloud api).
//
// la diferencia con whatsmeow no es solo de api, es de modelo: aqui no hay
// socket abierto ni sesion en postgres. meta llama por webhook cuando llega un
// mensaje y nosotros llamamos a graph cuando queremos enviar. por eso
// Arrancar no conecta nada: solo valida que hay credenciales.
//
// §5.5 del plan. las credenciales son cuatro:
//
//	WHATSAPP_ACCESS_TOKEN     para llamar a graph
//	WHATSAPP_APP_SECRET       para comprobar la firma del webhook
//	WHATSAPP_PHONE_NUMBER_ID  el numero emisor
//	WHATSAPP_VERIFY_TOKEN     el reto del GET de verificacion
package transportes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"ros/backend/interno/canal"
)

// ConfigMeta es lo que necesita el transporte para funcionar.
type ConfigMeta struct {
	TokenAcceso  string
	SecretoApp   string
	IDNumero     string
	TokenWebhook string
	VersionGraph string
	// URLGraph se puede cambiar en los tests para no salir a internet
	URLGraph string
}

// WhatsAppMeta es el plan b para cuando el numero se bloquee (§2.6 del plan).
type WhatsAppMeta struct {
	cfg     ConfigMeta
	cliente *http.Client

	// eventos es el canal hacia los servicios. no es de 64 huecos como el de
	// whatsmeow: meta manda un webhook por mensaje, no rafagas de miles
	eventos chan canal.Evento

	mu        sync.RWMutex
	estado    canal.Estado
	arrancado bool
	cerrado   bool
}

// NuevoWhatsAppMeta arma el transporte. no hace red: eso es Arrancar.
func NuevoWhatsAppMeta(cfg ConfigMeta) *WhatsAppMeta {
	if cfg.VersionGraph == "" {
		cfg.VersionGraph = "v21.0"
	}
	if cfg.URLGraph == "" {
		cfg.URLGraph = "https://graph.facebook.com"
	}
	return &WhatsAppMeta{
		cfg:     cfg,
		cliente: &http.Client{Timeout: 20 * time.Second},
		eventos: make(chan canal.Evento, 64),
	}
}

// Arrancar no abre conexion: la cloud api es webhook entrante + llamadas
// salientes. lo unico que se hace es comprobar que hay credenciales, para
// fallar al arrancar y no al primer mensaje.
func (w *WhatsAppMeta) Arrancar(ctx context.Context) error {
	if w.cfg.TokenAcceso == "" {
		return fmt.Errorf("falta WHATSAPP_ACCESS_TOKEN")
	}
	if w.cfg.IDNumero == "" {
		return fmt.Errorf("falta WHATSAPP_PHONE_NUMBER_ID")
	}

	w.mu.Lock()
	w.arrancado = true
	// vinculado=true desde el principio: en meta no hay QR que escanear. el
	// numero ya es nuestro, lo que falta es que meta mande los webhooks
	w.estado = canal.Estado{Vinculado: true, Conectado: true}
	w.mu.Unlock()

	slog.Info("transporte meta listo",
		"numero_id", w.cfg.IDNumero,
		"graph", w.cfg.VersionGraph,
		"firma_webhook", w.cfg.SecretoApp != "",
	)
	return nil
}

func (w *WhatsAppMeta) Detener(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cerrado {
		return nil
	}
	w.cerrado = true
	w.estado = canal.Estado{Vinculado: true, Conectado: false}
	close(w.eventos)
	return nil
}

func (w *WhatsAppMeta) Eventos() <-chan canal.Evento { return w.eventos }

func (w *WhatsAppMeta) Estado() canal.Estado {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.estado
}

// NombreChat no aplica: meta no expone nombres de grupos ni de canales a
// traves de la cloud api, y las personas vienen con profile.name en el
// webhook, que se guarda al ingerir. devolver "" deja que la bandeja caiga al
// numero, que es lo correcto aqui.
func (w *WhatsAppMeta) NombreChat(context.Context, string) (string, error) {
	return "", nil
}

// Enviar manda un texto por la cloud api y devuelve el wamid.
func (w *WhatsAppMeta) Enviar(ctx context.Context, jid, texto string) (string, error) {
	if texto == "" {
		return "", fmt.Errorf("texto vacio")
	}

	destino := jidAUsuarioMeta(jid)
	if destino == "" {
		return "", fmt.Errorf("jid sin numero: %q", jid)
	}

	cuerpo := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                destino,
		"type":              "text",
		"text": map[string]any{
			"preview_url": false,
			"body":        texto,
		},
	}

	datos, err := json.Marshal(cuerpo)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s/%s/messages", w.cfg.URLGraph, w.cfg.VersionGraph, w.cfg.IDNumero)
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(datos))
	if err != nil {
		return "", err
	}
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("Authorization", "Bearer "+w.cfg.TokenAcceso)

	respuesta, err := w.cliente.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("no pude llamar a graph: %w", err)
	}
	defer respuesta.Body.Close()

	recibido, err := io.ReadAll(io.LimitReader(respuesta.Body, 1<<20))
	if err != nil {
		return "", err
	}

	if respuesta.StatusCode != http.StatusOK {
		// graph devuelve el porque en el cuerpo; sin el, depurar es a ciegas
		return "", fmt.Errorf("graph respondio %d: %s", respuesta.StatusCode, recortar(string(recibido), 400))
	}

	var salida struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(recibido, &salida); err != nil {
		return "", fmt.Errorf("respuesta de graph ilegible: %w", err)
	}
	if len(salida.Messages) == 0 {
		return "", fmt.Errorf("graph no devolvio id de mensaje: %s", recortar(string(recibido), 200))
	}

	return salida.Messages[0].ID, nil
}

// jidAUsuarioMeta se queda con el numero. en la cloud api no se usan jids con
// sufijo: se manda el telefono en formato internacional sin el "+".
func jidAUsuarioMeta(jid string) string {
	numero := jid
	if i := strings.Index(jid, "@"); i >= 0 {
		numero = jid[:i]
	}
	numero = strings.TrimPrefix(numero, "+")
	numero = strings.ReplaceAll(numero, " ", "")

	// solo digitos: un jid de grupo (@g.us) o un lid no son numeros validos
	for _, r := range numero {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return numero
}

func recortar(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Empujar mete un evento en el canal, que es lo mismo que hace whatsmeow
// cuando el socket recibe algo. asi la ingesta no necesita dos caminos: lee de
// Eventos() y no le importa de que transporte venga.
//
// devuelve false si el transporte ya se detuvo, para no bloquearse en un canal
// cerrado (el webhook puede llegar mientras se apaga).
func (w *WhatsAppMeta) Empujar(ev canal.Evento) bool {
	w.mu.RLock()
	cerrado := w.cerrado
	w.mu.RUnlock()
	if cerrado {
		return false
	}

	select {
	case w.eventos <- ev:
		return true
	default:
		// 64 huecos llenos: meta reintenta el webhook durante 7 dias, asi que
		// se prefiere rechazar y dejar que reintente antes que bloquear
		slog.Warn("canal de eventos de meta lleno, descarto el evento", "jid", ev.ChatJID)
		return false
	}
}

// DescargarMedia en meta no se puede implementar igual que en whatsmeow.
//
// la cloud api no manda los bytes: manda un "media id" y hay que pedir una url
// temporal a graph con dos saltos (/media/{id} para la url, y luego GET a esa
// url con el mismo token). ademas el id solo viaja en el webhook, que hoy se
// descarta al no guardar media.
//
// se devuelve ErrSinMedia a proposito: es el mismo camino que "ya no lo tengo
// en memoria" en whatsmeow, y la interfaz lo trata igual. implementarlo de
// verdad necesita guardar el media id, que es una columna nueva y otro
// despliegue; queda anotado en el plan (§4.3 del ESTADO).
func (w *WhatsAppMeta) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	return nil, fmt.Errorf("%w: la cloud api necesita el media id, que aun no se guarda", ErrSinMedia)
}

// EnviarArchivo en la cloud api son dos pasos: subir los bytes a /media y
// luego mandar el mensaje con el id que devuelve graph. El nombre va en el
// cuerpo del documento; el mime lo pone la subida.
func (w *WhatsAppMeta) EnviarArchivo(ctx context.Context, jid, nombre, mime string, datos []byte, pie string) (string, error) {
	destino := jidAUsuarioMeta(jid)
	if destino == "" {
		return "", fmt.Errorf("jid sin numero: %q", jid)
	}
	if len(datos) == 0 {
		return "", errors.New("el archivo esta vacio")
	}

	// 1) subir. multipart porque graph no acepta otra cosa
	var cuerpo bytes.Buffer
	escritor := multipart.NewWriter(&cuerpo)
	if err := escritor.WriteField("messaging_product", "whatsapp"); err != nil {
		return "", err
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	if err := escritor.WriteField("type", mime); err != nil {
		return "", err
	}
	if nombre == "" {
		nombre = "archivo"
	}
	parte, err := escritor.CreateFormFile("file", nombre)
	if err != nil {
		return "", err
	}
	if _, err := parte.Write(datos); err != nil {
		return "", err
	}
	if err := escritor.Close(); err != nil {
		return "", err
	}

	urlSubida := fmt.Sprintf("%s/%s/%s/media", w.cfg.URLGraph, w.cfg.VersionGraph, w.cfg.IDNumero)
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, urlSubida, &cuerpo)
	if err != nil {
		return "", err
	}
	peticion.Header.Set("Content-Type", escritor.FormDataContentType())
	peticion.Header.Set("Authorization", "Bearer "+w.cfg.TokenAcceso)

	respuesta, err := w.cliente.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("no pude subir el archivo: %w", err)
	}
	defer respuesta.Body.Close()

	recibido, err := io.ReadAll(io.LimitReader(respuesta.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if respuesta.StatusCode != http.StatusOK && respuesta.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("graph respondio %d al subir: %s", respuesta.StatusCode, recortar(string(recibido), 400))
	}
	var subida struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(recibido, &subida); err != nil || subida.ID == "" {
		return "", fmt.Errorf("graph no devolvio id de archivo: %s", recortar(string(recibido), 200))
	}

	// 2) mandar el mensaje que apunta al archivo subido
	tipo := "document"
	if strings.HasPrefix(mime, "image/") {
		tipo = "image"
	}
	contenido := map[string]any{
		"id":       subida.ID,
		"filename": nombre,
	}
	if pie != "" {
		contenido["caption"] = pie
	}
	mensaje := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                destino,
		"type":              tipo,
		tipo:                contenido,
	}
	datosMsg, err := json.Marshal(mensaje)
	if err != nil {
		return "", err
	}
	urlMensajes := fmt.Sprintf("%s/%s/%s/messages", w.cfg.URLGraph, w.cfg.VersionGraph, w.cfg.IDNumero)
	peticion, err = http.NewRequestWithContext(ctx, http.MethodPost, urlMensajes, bytes.NewReader(datosMsg))
	if err != nil {
		return "", err
	}
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("Authorization", "Bearer "+w.cfg.TokenAcceso)

	respuesta, err = w.cliente.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("no pude mandar el mensaje: %w", err)
	}
	defer respuesta.Body.Close()

	recibido, err = io.ReadAll(io.LimitReader(respuesta.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if respuesta.StatusCode != http.StatusOK {
		return "", fmt.Errorf("graph respondio %d al enviar: %s", respuesta.StatusCode, recortar(string(recibido), 400))
	}
	var salida struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(recibido, &salida); err != nil || len(salida.Messages) == 0 {
		return "", fmt.Errorf("graph no devolvio id de mensaje: %s", recortar(string(recibido), 200))
	}
	return salida.Messages[0].ID, nil
}

// Reaccionar en la cloud api necesita el message id de meta (wamid), que hoy no
// se guarda. se devuelve ErrSinReaccion para que el agente no crea que funcionó.
func (w *WhatsAppMeta) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	return ErrSinReaccion
}
