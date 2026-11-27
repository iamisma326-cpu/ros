package transportes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"ros/backend/interno/canal"
)

const (
	telegramURLBase       = "https://api.telegram.org"
	telegramVidaCodigo    = 15 * time.Minute
	telegramTimeoutPoll   = 25 * time.Second
	telegramTimeoutNormal = 20 * time.Second
	telegramMaxRespuesta  = 4 << 20
)

var (
	ErrTelegramSinToken = errors.New("telegram no tiene un token de bot configurado")
	ErrTelegramSinChat  = errors.New("el destino no es un chat de telegram")
)

type ConfigTelegram struct {
	URLBase string
	Cliente *http.Client
	Ahora   func() time.Time
}

type TelegramBot struct {
	ID       int64
	Username string
	Nombre   string
}

type TelegramCandidato struct {
	ID       string
	Nombre   string
	Username string
}

type TelegramDatos struct {
	Configurado     bool
	Conectado       bool
	BotUsername     string
	BotNombre       string
	AllowedUserID   string
	AllowedName     string
	AllowedUsername string
	Candidato       *TelegramCandidato
	CodigoActivo    bool
	PairingExpires  time.Time
	UltimoError     string
}

type telegramArchivo struct {
	FileID string
	MIME   string
	Nombre string
	Tamano int64
}

type Telegram struct {
	mu sync.RWMutex

	token         string
	botID         int64
	botUsername   string
	botNombre     string
	allowedUserID string
	allowedName   string
	allowedUser   string
	candidate     *TelegramCandidato
	pairingCode   string
	pairingExpira time.Time
	offset        int64
	conectado     bool
	corriendo     bool
	generacion    int
	ultimoError   string
	cancelar      context.CancelFunc

	eventos  chan canal.Evento
	archivos map[string]telegramArchivo
	cliente  *http.Client
	urlBase  string
	ahora    func() time.Time
}

func NuevoTelegram(cfg ConfigTelegram) *Telegram {
	base := strings.TrimRight(strings.TrimSpace(cfg.URLBase), "/")
	if base == "" {
		base = telegramURLBase
	}
	cliente := cfg.Cliente
	if cliente == nil {
		cliente = &http.Client{Timeout: 45 * time.Second}
	}
	ahora := cfg.Ahora
	if ahora == nil {
		ahora = time.Now
	}
	return &Telegram{
		eventos:  make(chan canal.Evento, 64),
		archivos: map[string]telegramArchivo{},
		cliente:  cliente,
		urlBase:  base,
		ahora:    ahora,
	}
}

// AplicarConfig carga lo que ya estaba guardado. No llama a la API: el arranque
// no se cae porque Telegram esté lento, y un token viejo se nota en el estado.
func (t *Telegram) AplicarConfig(token, botUsername, botNombre, allowedID, allowedName, allowedUsername, code string, expira time.Time, candidato *TelegramCandidato) {
	token = strings.TrimSpace(token)
	t.mu.Lock()
	defer t.mu.Unlock()

	if token != t.token {
		t.offset = 0
	}
	t.token = token
	t.botUsername = strings.TrimSpace(strings.TrimPrefix(botUsername, "@"))
	t.botNombre = strings.TrimSpace(botNombre)
	t.allowedUserID = strings.TrimSpace(allowedID)
	t.allowedName = strings.TrimSpace(allowedName)
	t.allowedUser = strings.TrimSpace(strings.TrimPrefix(allowedUsername, "@"))
	t.pairingCode = strings.TrimSpace(code)
	t.pairingExpira = expira
	t.candidate = copiarCandidato(candidato)
	t.ultimoError = ""
}

func copiarCandidato(c *TelegramCandidato) *TelegramCandidato {
	if c == nil {
		return nil
	}
	copia := *c
	return &copia
}

func (t *Telegram) VerificarToken(ctx context.Context, token string) (TelegramBot, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return TelegramBot{}, ErrTelegramSinToken
	}
	var usuario tgUsuario
	if err := t.llamar(ctx, token, "getMe", nil, &usuario); err != nil {
		return TelegramBot{}, err
	}
	if usuario.ID == 0 {
		return TelegramBot{}, errors.New("telegram devolvió un bot sin id")
	}
	nombre := nombreCompleto(usuario.FirstName, usuario.LastName)
	if nombre == "" {
		nombre = usuario.Username
	}
	return TelegramBot{ID: usuario.ID, Username: usuario.Username, Nombre: nombre}, nil
}

func (t *Telegram) Datos() TelegramDatos {
	t.mu.RLock()
	defer t.mu.RUnlock()
	expira := t.pairingExpira
	return TelegramDatos{
		Configurado:     t.token != "",
		Conectado:       t.conectado,
		BotUsername:     t.botUsername,
		BotNombre:       t.botNombre,
		AllowedUserID:   t.allowedUserID,
		AllowedName:     t.allowedName,
		AllowedUsername: t.allowedUser,
		Candidato:       copiarCandidato(t.candidate),
		CodigoActivo:    t.pairingCode != "" && !expira.IsZero() && t.ahora().Before(expira),
		PairingExpires:  expira,
		UltimoError:     t.ultimoError,
	}
}

// EstadoTelegram lo consume el prompt para saber qué hay conectado de verdad.
func (t *Telegram) EstadoTelegram() (configurado, conectado, emparejado bool, usuario, ultimoError string) {
	d := t.Datos()
	usuario = d.AllowedUsername
	if usuario == "" {
		usuario = d.BotUsername
	}
	if usuario != "" && !strings.HasPrefix(usuario, "@") {
		usuario = "@" + usuario
	}
	return d.Configurado, d.Conectado, d.AllowedUserID != "", usuario, d.UltimoError
}

func (t *Telegram) GenerarCodigo() (string, time.Time, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token == "" || t.botUsername == "" {
		return "", time.Time{}, ErrTelegramSinToken
	}
	crudo := make([]byte, 16)
	if _, err := rand.Read(crudo); err != nil {
		return "", time.Time{}, fmt.Errorf("no pude generar el código: %w", err)
	}
	code := hex.EncodeToString(crudo)
	expira := t.ahora().Add(telegramVidaCodigo)
	t.pairingCode = code
	t.pairingExpira = expira
	t.candidate = nil
	return code, expira, nil
}

func (t *Telegram) AplicarCodigo(code string, expira time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pairingCode = strings.TrimSpace(code)
	t.pairingExpira = expira
}

func (t *Telegram) LimpiarCodigo() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pairingCode = ""
	t.pairingExpira = time.Time{}
	t.candidate = nil
}

func (t *Telegram) EnlaceVinculacion() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.pairingCode == "" || t.botUsername == "" {
		return ""
	}
	return "https://t.me/" + url.PathEscape(t.botUsername) + "?start=" + url.QueryEscape(t.pairingCode)
}

func (t *Telegram) Permitir(id, nombre, username string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.allowedUserID = strings.TrimSpace(id)
	t.allowedName = strings.TrimSpace(nombre)
	t.allowedUser = strings.TrimSpace(strings.TrimPrefix(username, "@"))
	t.pairingCode = ""
	t.pairingExpira = time.Time{}
	t.candidate = nil
}

func (t *Telegram) UsuarioDeID(ctx context.Context, id string) (string, string, error) {
	if strings.TrimSpace(id) == "" {
		return "", "", errors.New("falta el id de telegram")
	}
	var chat tgChat
	if err := t.llamarConTokenGuardado(ctx, "getChat", map[string]any{"chat_id": id}, &chat); err != nil {
		return "", "", err
	}
	nombre := strings.TrimSpace(strings.Join([]string{chat.FirstName, chat.LastName}, " "))
	if nombre == "" {
		nombre = chat.Title
	}
	if nombre == "" {
		nombre = chat.Username
	}
	return nombre, chat.Username, nil
}

func (t *Telegram) Arrancar(ctx context.Context) error {
	t.mu.Lock()
	if t.token == "" {
		t.mu.Unlock()
		return ErrTelegramSinToken
	}
	if t.corriendo {
		t.mu.Unlock()
		return nil
	}
	ctx, cancelar := context.WithCancel(ctx)
	t.cancelar = cancelar
	t.corriendo = true
	t.generacion++
	generacion := t.generacion
	t.mu.Unlock()

	go t.pollar(ctx, generacion)
	return nil
}

func (t *Telegram) Detener(context.Context) error {
	t.mu.Lock()
	cancelar := t.cancelar
	t.cancelar = nil
	t.corriendo = false
	t.conectado = false
	t.generacion++
	t.mu.Unlock()
	if cancelar != nil {
		cancelar()
	}
	return nil
}

func (t *Telegram) Desvincular(ctx context.Context) error {
	_ = t.Detener(ctx)
	t.mu.Lock()
	t.token = ""
	t.botID = 0
	t.botUsername = ""
	t.botNombre = ""
	t.allowedUserID = ""
	t.allowedName = ""
	t.allowedUser = ""
	t.candidate = nil
	t.pairingCode = ""
	t.pairingExpira = time.Time{}
	t.offset = 0
	t.ultimoError = ""
	t.mu.Unlock()
	return nil
}

func (t *Telegram) DetenerVinculacion() {}

func (t *Telegram) Eventos() <-chan canal.Evento { return t.eventos }

func (t *Telegram) Estado() canal.Estado {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return canal.Estado{
		Vinculado:   t.token != "" && t.allowedUserID != "",
		Conectado:   t.conectado,
		Numero:      t.allowedUserID,
		UltimoError: t.ultimoError,
	}
}

func (t *Telegram) Enviar(ctx context.Context, chatJID, texto string) (string, error) {
	chatID, err := chatIDDeJID(chatJID)
	if err != nil {
		return "", err
	}
	var mensaje tgMensaje
	if err := t.llamarConTokenGuardado(ctx, "sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     texto,
		"disable_web_page_preview": true,
	}, &mensaje); err != nil {
		return "", err
	}
	return strconv.FormatInt(mensaje.MessageID, 10), nil
}

func (t *Telegram) NombreChat(ctx context.Context, chatJID string) (string, error) {
	chatID, err := chatIDDeJID(chatJID)
	if err != nil {
		return "", err
	}
	var chat tgChat
	if err := t.llamarConTokenGuardado(ctx, "getChat", map[string]any{"chat_id": chatID}, &chat); err != nil {
		return "", err
	}
	if nombre := strings.TrimSpace(chat.Title); nombre != "" {
		return nombre, nil
	}
	if nombre := nombreCompleto(chat.FirstName, chat.LastName); nombre != "" {
		return nombre, nil
	}
	return chat.Username, nil
}

func (t *Telegram) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	chatID, err := chatIDDeJID(chatJID)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(strings.TrimSpace(msgID), 10, 64)
	if err != nil || id <= 0 {
		return errors.New("el id del mensaje de telegram no es válido")
	}
	return t.llamarConTokenGuardado(ctx, "setMessageReaction", map[string]any{
		"chat_id":    chatID,
		"message_id": id,
		"reaction":   []map[string]string{{"type": "emoji", "emoji": emoji}},
	}, nil)
}

func (t *Telegram) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	clave := chatJID + "|" + msgID
	t.mu.RLock()
	archivo, hay := t.archivos[clave]
	token := t.token
	t.mu.RUnlock()
	if !hay || archivo.FileID == "" {
		return nil, canal.ErrSinMedia
	}
	if token == "" {
		return nil, ErrTelegramSinToken
	}

	var fichero tgArchivo
	if err := t.llamar(ctx, token, "getFile", map[string]any{"file_id": archivo.FileID}, &fichero); err != nil {
		return nil, err
	}
	if fichero.FilePath == "" {
		return nil, errors.New("telegram no devolvió la ruta del archivo")
	}
	destino := t.urlBase + "/file/bot" + token + "/" + fichero.FilePath
	peticion, err := http.NewRequestWithContext(ctx, http.MethodGet, destino, nil)
	if err != nil {
		return nil, err
	}
	respuesta, err := t.cliente.Do(peticion)
	if err != nil {
		return nil, fmt.Errorf("no pude bajar el archivo de telegram: %w", err)
	}
	defer respuesta.Body.Close()
	if respuesta.StatusCode < 200 || respuesta.StatusCode >= 300 {
		return nil, fmt.Errorf("telegram respondió %d al bajar el archivo", respuesta.StatusCode)
	}
	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	return datos, nil
}

func (t *Telegram) pollar(ctx context.Context, generacion int) {
	defer func() {
		t.mu.Lock()
		if t.generacion == generacion {
			t.corriendo = false
			t.conectado = false
			t.cancelar = nil
		}
		t.mu.Unlock()
	}()

	for {
		if ctx.Err() != nil {
			return
		}
		actualizaciones, err := t.getUpdates(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			t.mu.Lock()
			t.conectado = false
			t.ultimoError = err.Error()
			t.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}

		t.mu.Lock()
		t.conectado = true
		t.ultimoError = ""
		t.mu.Unlock()

		for _, actualizacion := range actualizaciones {
			if ctx.Err() != nil {
				return
			}
			t.procesar(ctx, actualizacion)
			t.mu.Lock()
			if actualizacion.UpdateID >= t.offset {
				t.offset = actualizacion.UpdateID + 1
			}
			t.mu.Unlock()
		}
	}
}

func (t *Telegram) getUpdates(ctx context.Context) ([]tgActualizacion, error) {
	t.mu.RLock()
	token := t.token
	offset := t.offset
	t.mu.RUnlock()
	if token == "" {
		return nil, ErrTelegramSinToken
	}
	carga := map[string]any{
		"timeout":         int(telegramTimeoutPoll / time.Second),
		"allowed_updates": []string{"message"},
	}
	if offset > 0 {
		carga["offset"] = offset
	}
	var actualizaciones []tgActualizacion
	if err := t.llamar(ctx, token, "getUpdates", carga, &actualizaciones); err != nil {
		return nil, err
	}
	return actualizaciones, nil
}

func (t *Telegram) procesar(ctx context.Context, actualizacion tgActualizacion) {
	mensaje := actualizacion.Message
	if mensaje == nil || mensaje.Chat.Type != "private" {
		return
	}
	if mensaje.From == nil {
		return
	}
	chatID := strconv.FormatInt(mensaje.Chat.ID, 10)
	chatJID := JIDTelegram(chatID)
	autorID := strconv.FormatInt(mensaje.From.ID, 10)
	texto := strings.TrimSpace(mensaje.Text)
	if texto == "" {
		texto = strings.TrimSpace(mensaje.Caption)
	}

	if comando, argumento := telegramComando(texto); comando == "start" {
		t.procesarStart(ctx, mensaje, chatID, autorID, argumento)
		return
	}

	t.mu.RLock()
	permitido := t.allowedUserID != "" && t.allowedUserID == autorID
	candidato := t.candidate
	t.mu.RUnlock()
	if !permitido {
		if candidato != nil && candidato.ID == autorID {
			_, _ = t.Enviar(ctx, chatJID, "Confirma esta cuenta en Rous ✨ para empezar.")
			return
		}
		_, _ = t.Enviar(ctx, chatJID, "Este bot está reservado para su dueño. Pide un enlace de vinculación desde Rous ✨.")
		return
	}

	archivo, mediaTipo := mediaDeMensaje(mensaje)
	if texto == "" && mediaTipo == canal.MediaNinguno {
		return
	}
	if archivo != nil {
		t.mu.Lock()
		t.archivos[chatJID+"|"+strconv.FormatInt(mensaje.MessageID, 10)] = *archivo
		t.mu.Unlock()
	}

	evento := canal.Evento{
		Tipo:        canal.EventoMensaje,
		MensajeID:   strconv.FormatInt(mensaje.MessageID, 10),
		ChatJID:     chatJID,
		AutorJID:    chatJID,
		Texto:       texto,
		MediaTipo:   mediaTipo,
		MediaMIME:   "",
		MediaNombre: "",
	}
	if archivo != nil {
		evento.MediaMIME = archivo.MIME
		evento.MediaNombre = archivo.Nombre
		evento.MediaTamano = archivo.Tamano
	}
	select {
	case t.eventos <- evento:
	case <-ctx.Done():
	}
}

func (t *Telegram) procesarStart(ctx context.Context, mensaje *tgMensaje, chatID, autorID, argumento string) {
	chatJID := JIDTelegram(chatID)
	t.mu.RLock()
	codigo := t.pairingCode
	expira := t.pairingExpira
	permitido := t.allowedUserID != "" && t.allowedUserID == autorID
	t.mu.RUnlock()

	if argumento == "" {
		if permitido {
			_, _ = t.Enviar(ctx, chatJID, "Ya estás vinculado con Rous ✨. Escríbeme lo que necesites.")
		} else {
			_, _ = t.Enviar(ctx, chatJID, "Abre Rous ✨, entra en Ajustes → Cuentas y conexiones → WhatsApp y Telegram y genera un enlace de vinculación.")
		}
		return
	}

	if codigo == "" || expira.IsZero() || t.ahora().After(expira) || argumento != codigo {
		_, _ = t.Enviar(ctx, chatJID, "Ese código no vale o ya caducó. Genera uno nuevo desde Rous ✨, en Ajustes → Cuentas y conexiones → WhatsApp y Telegram.")
		return
	}

	nombre := nombreCompleto(mensaje.From.FirstName, mensaje.From.LastName)
	if nombre == "" {
		nombre = mensaje.From.Username
	}
	t.mu.Lock()
	t.candidate = &TelegramCandidato{
		ID:       autorID,
		Nombre:   nombre,
		Username: strings.TrimPrefix(mensaje.From.Username, "@"),
	}
	t.pairingCode = ""
	t.pairingExpira = time.Time{}
	t.mu.Unlock()

	_, _ = t.Enviar(ctx, chatJID, "Cuenta detectada. Vuelve a Rous ✨ y confirma que eres tú para terminar la conexión.")
}

func (t *Telegram) llamarConTokenGuardado(ctx context.Context, metodo string, carga any, salida any) error {
	t.mu.RLock()
	token := t.token
	t.mu.RUnlock()
	if token == "" {
		return ErrTelegramSinToken
	}
	return t.llamar(ctx, token, metodo, carga, salida)
}

func (t *Telegram) llamar(ctx context.Context, token, metodo string, carga any, salida any) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrTelegramSinToken
	}
	cuerpo := []byte("{}")
	if carga != nil {
		datos, err := json.Marshal(carga)
		if err != nil {
			return err
		}
		cuerpo = datos
	}

	espera := telegramTimeoutNormal
	if metodo == "getUpdates" {
		espera = telegramTimeoutPoll + 10*time.Second
	}
	ctx, cancelar := context.WithTimeout(ctx, espera)
	defer cancelar()

	destino := t.urlBase + "/bot" + token + "/" + metodo
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, destino, strings.NewReader(string(cuerpo)))
	if err != nil {
		return err
	}
	peticion.Header.Set("Content-Type", "application/json")

	respuesta, err := t.cliente.Do(peticion)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("no pude hablar con telegram: %w", err)
	}
	defer respuesta.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, telegramMaxRespuesta))
	if err != nil {
		return err
	}
	var sobre tgRespuesta
	if err := json.Unmarshal(datos, &sobre); err != nil {
		return fmt.Errorf("telegram devolvió una respuesta ilegible (%d)", respuesta.StatusCode)
	}
	if !sobre.OK {
		motivo := strings.TrimSpace(sobre.Description)
		if motivo == "" {
			motivo = fmt.Sprintf("error %d", sobre.ErrorCode)
		}
		return fmt.Errorf("telegram rechazó %s: %s", metodo, motivo)
	}
	if salida == nil {
		return nil
	}
	if len(sobre.Result) == 0 || string(sobre.Result) == "null" {
		return nil
	}
	if err := json.Unmarshal(sobre.Result, salida); err != nil {
		return fmt.Errorf("no pude leer la respuesta de telegram: %w", err)
	}
	return nil
}

func JIDTelegram(chatID string) string { return "telegram:" + strings.TrimSpace(chatID) }

func chatIDDeJID(chatJID string) (string, error) {
	if !strings.HasPrefix(chatJID, "telegram:") {
		return "", ErrTelegramSinChat
	}
	id := strings.TrimSpace(strings.TrimPrefix(chatJID, "telegram:"))
	if id == "" {
		return "", ErrTelegramSinChat
	}
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return "", fmt.Errorf("chat de telegram inválido: %q", chatJID)
	}
	return id, nil
}

func telegramComando(texto string) (string, string) {
	campos := strings.Fields(texto)
	if len(campos) == 0 || !strings.HasPrefix(campos[0], "/") {
		return "", ""
	}
	comando := strings.TrimPrefix(campos[0], "/")
	if i := strings.IndexByte(comando, '@'); i >= 0 {
		comando = comando[:i]
	}
	comando = strings.ToLower(comando)
	argumento := ""
	if len(campos) > 1 {
		argumento = campos[1]
	}
	return comando, argumento
}

func mediaDeMensaje(m *tgMensaje) (*telegramArchivo, canal.TipoMedia) {
	switch {
	case len(m.Photo) > 0:
		foto := m.Photo[len(m.Photo)-1]
		return &telegramArchivo{FileID: foto.FileID, MIME: "image/jpeg", Nombre: "foto.jpg", Tamano: int64(foto.FileSize)}, canal.MediaImagen
	case m.Document != nil:
		return &telegramArchivo{
			FileID: m.Document.FileID, MIME: m.Document.MIME, Nombre: m.Document.FileName,
			Tamano: int64(m.Document.FileSize),
		}, canal.MediaDocumento
	case m.Audio != nil:
		return &telegramArchivo{
			FileID: m.Audio.FileID, MIME: m.Audio.MIME, Nombre: m.Audio.FileName,
			Tamano: int64(m.Audio.FileSize),
		}, canal.MediaAudio
	case m.Voice != nil:
		return &telegramArchivo{FileID: m.Voice.FileID, MIME: m.Voice.MIME, Nombre: "nota-de-voz.ogg", Tamano: int64(m.Voice.FileSize)}, canal.MediaAudio
	case m.Video != nil:
		return &telegramArchivo{
			FileID: m.Video.FileID, MIME: m.Video.MIME, Nombre: m.Video.FileName,
			Tamano: int64(m.Video.FileSize),
		}, canal.MediaVideo
	case m.VideoNote != nil:
		return &telegramArchivo{FileID: m.VideoNote.FileID, MIME: "video/mp4", Nombre: "video-nota.mp4", Tamano: int64(m.VideoNote.FileSize)}, canal.MediaVideo
	case m.Sticker != nil:
		return &telegramArchivo{FileID: m.Sticker.FileID, MIME: "image/webp", Nombre: "sticker.webp", Tamano: int64(m.Sticker.FileSize)}, canal.MediaSticker
	}
	return nil, canal.MediaNinguno
}

func nombreCompleto(nombre, apellido string) string {
	return strings.TrimSpace(strings.Join([]string{nombre, apellido}, " "))
}

type tgRespuesta struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
}

type tgActualizacion struct {
	UpdateID int64      `json:"update_id"`
	Message  *tgMensaje `json:"message"`
}

type tgUsuario struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type tgChat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type tgMensaje struct {
	MessageID int64      `json:"message_id"`
	From      *tgUsuario `json:"from"`
	Chat      tgChat     `json:"chat"`
	Text      string     `json:"text"`
	Caption   string     `json:"caption"`
	Photo     []struct {
		FileID   string `json:"file_id"`
		FileSize int    `json:"file_size"`
	} `json:"photo"`
	Document *struct {
		FileID   string `json:"file_id"`
		FileName string `json:"file_name"`
		MIME     string `json:"mime_type"`
		FileSize int    `json:"file_size"`
	} `json:"document"`
	Audio *struct {
		FileID   string `json:"file_id"`
		FileName string `json:"file_name"`
		MIME     string `json:"mime_type"`
		FileSize int    `json:"file_size"`
	} `json:"audio"`
	Voice *struct {
		FileID   string `json:"file_id"`
		MIME     string `json:"mime_type"`
		FileSize int    `json:"file_size"`
	} `json:"voice"`
	Video *struct {
		FileID   string `json:"file_id"`
		FileName string `json:"file_name"`
		MIME     string `json:"mime_type"`
		FileSize int    `json:"file_size"`
	} `json:"video"`
	VideoNote *struct {
		FileID   string `json:"file_id"`
		FileSize int    `json:"file_size"`
	} `json:"video_note"`
	Sticker *struct {
		FileID   string `json:"file_id"`
		FileSize int    `json:"file_size"`
	} `json:"sticker"`
}

type tgArchivo struct {
	FilePath string `json:"file_path"`
}
