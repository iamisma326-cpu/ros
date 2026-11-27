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

type ConfigMeta struct {
	TokenAcceso  string
	SecretoApp   string
	IDNumero     string
	TokenWebhook string
	VersionGraph string
	URLGraph     string
}

type WhatsAppMeta struct {
	cfg     ConfigMeta
	cliente *http.Client

	eventos chan canal.Evento

	mu        sync.RWMutex
	estado    canal.Estado
	arrancado bool
	cerrado   bool
}

// que el canal sepa que este transporte puede mandar plantillas de verdad
var _ canal.EnviadorDePlantillas = (*WhatsAppMeta)(nil)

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

func (w *WhatsAppMeta) Arrancar(ctx context.Context) error {
	if w.cfg.TokenAcceso == "" {
		return fmt.Errorf("falta WHATSAPP_ACCESS_TOKEN")
	}
	if w.cfg.IDNumero == "" {
		return fmt.Errorf("falta WHATSAPP_PHONE_NUMBER_ID")
	}

	w.mu.Lock()
	w.arrancado = true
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

func (w *WhatsAppMeta) NombreChat(context.Context, string) (string, error) {
	return "", nil
}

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

// EnviarPlantilla manda una plantilla aprobada. Es el único camino cuando la
// ventana de 24 horas está cerrada: WhatsApp rechaza el texto libre.
func (w *WhatsAppMeta) EnviarPlantilla(ctx context.Context, jid, nombre, idioma string,
	variables []string) (string, error) {

	destino := jidAUsuarioMeta(jid)
	if destino == "" {
		return "", fmt.Errorf("jid sin numero: %q", jid)
	}
	if nombre == "" {
		return "", fmt.Errorf("falta el nombre de la plantilla")
	}
	if idioma == "" {
		idioma = "es"
	}

	parametros := make([]map[string]any, 0, len(variables))
	for _, variable := range variables {
		parametros = append(parametros, map[string]any{
			"type": "text",
			"text": variable,
		})
	}

	plantilla := map[string]any{
		"name":     nombre,
		"language": map[string]any{"code": idioma},
	}
	if len(parametros) > 0 {
		plantilla["components"] = []map[string]any{
			{"type": "body", "parameters": parametros},
		}
	}

	cuerpo := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                destino,
		"type":              "template",
		"template":          plantilla,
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

func jidAUsuarioMeta(jid string) string {
	numero := jid
	if i := strings.Index(jid, "@"); i >= 0 {
		numero = jid[:i]
	}
	numero = strings.TrimPrefix(numero, "+")
	numero = strings.ReplaceAll(numero, " ", "")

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
		slog.Warn("canal de eventos de meta lleno, descarto el evento", "jid", ev.ChatJID)
		return false
	}
}

func (w *WhatsAppMeta) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	return nil, fmt.Errorf("%w: la cloud api necesita el media id, que aun no se guarda", ErrSinMedia)
}

func (w *WhatsAppMeta) EnviarArchivo(ctx context.Context, jid, nombre, mime string, datos []byte, pie string) (string, error) {
	destino := jidAUsuarioMeta(jid)
	if destino == "" {
		return "", fmt.Errorf("jid sin numero: %q", jid)
	}
	if len(datos) == 0 {
		return "", errors.New("el archivo esta vacio")
	}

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

	tipo := "document"
	switch {
	case strings.HasPrefix(mime, "image/"):
		tipo = "image"
	case strings.HasPrefix(mime, "audio/"):
		tipo = "audio"
	}
	contenido := map[string]any{"id": subida.ID}
	if tipo != "audio" {
		contenido["filename"] = nombre
		if pie != "" {
			contenido["caption"] = pie
		}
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

func (w *WhatsAppMeta) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	return ErrSinReaccion
}
