package controladores

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/transportes"
)

const proveedorTelegram = "telegram"

// AlmacenTelegram es la parte del repositorio que usa el canal de Telegram.
// Va aparte de AlmacenCanales para no obligar a los dobles de prueba de
// WhatsApp a implementar columnas que no usan.
type AlmacenTelegram interface {
	Obtener(ctx context.Context, proveedor string) (repositorios.Canal, error)
	GuardarTelegram(ctx context.Context, c repositorios.Canal) error
	Borrar(ctx context.Context, proveedor string) error
}

func (c *ControladorCanales) telegramListo() bool {
	return c.RepoTelegram != nil && c.Telegram != nil
}

func (c *ControladorCanales) resumenTelegram(ctx context.Context) map[string]any {
	if !c.telegramListo() {
		return nil
	}
	cfg, err := c.RepoTelegram.Obtener(ctx, proveedorTelegram)
	if err != nil {
		slog.Warn("no pude leer el canal de telegram", "error", err)
	}
	d := c.Telegram.Datos()

	botUsername := d.BotUsername
	if botUsername == "" {
		botUsername = strings.TrimPrefix(cfg.TelegramBotUsername, "@")
	}
	botNombre := d.BotNombre
	if botNombre == "" {
		botNombre = cfg.TelegramBotName
	}
	allowedID := d.AllowedUserID
	if allowedID == "" {
		allowedID = cfg.TelegramAllowedUserID
	}
	allowedName := d.AllowedName
	if allowedName == "" {
		allowedName = cfg.TelegramAllowedName
	}
	allowedUsername := d.AllowedUsername
	if allowedUsername == "" {
		allowedUsername = cfg.TelegramAllowedUsername
	}
	candidato := d.Candidato
	if candidato == nil && cfg.TelegramCandidateID != "" {
		candidato = &transportes.TelegramCandidato{
			ID:       cfg.TelegramCandidateID,
			Nombre:   cfg.TelegramCandidateName,
			Username: cfg.TelegramCandidateUsername,
		}
	}
	expira := d.PairingExpires
	if expira.IsZero() && cfg.TelegramPairingExpires != nil {
		expira = *cfg.TelegramPairingExpires
	}

	enabled := cfg.Habilitado && (d.Configurado || len(cfg.TelegramTokenCifrado) > 0)
	estado := "disconnected"
	switch {
	case enabled && d.Conectado && allowedID != "":
		estado = "connected"
	case enabled && d.Configurado:
		estado = "connecting"
	}

	salida := map[string]any{
		"provider":        proveedorTelegram,
		"enabled":         enabled,
		"mode":            "polling",
		"connectionState": estado,
		"webhookStatus":   "registered",
		"accountHandle":   handleDeTelegram(botUsername),
		"accountName":     primerNoVacio(botNombre, botUsername),
	}
	if allowedID != "" {
		salida["allowedUserId"] = allowedID
		salida["pairedUser"] = primerNoVacio(allowedName, allowedUsername, "Tu cuenta de Telegram")
		if allowedUsername != "" {
			salida["pairedUsername"] = allowedUsername
		}
	}
	if candidato != nil {
		salida["pairingCandidate"] = map[string]any{
			"id":       candidato.ID,
			"name":     candidato.Nombre,
			"username": candidato.Username,
		}
	}
	if !expira.IsZero() {
		salida["pairingExpiresAt"] = expira.UTC().Format(time.RFC3339)
	}
	if d.UltimoError != "" {
		salida["error"] = d.UltimoError
	}
	return salida
}

func handleDeTelegram(usuario string) string {
	usuario = strings.TrimSpace(strings.TrimPrefix(usuario, "@"))
	if usuario == "" {
		return ""
	}
	return "@" + usuario
}

func primerNoVacio(valores ...string) string {
	for _, v := range valores {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (c *ControladorCanales) GuardarTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegramListo() {
		escribirError(w, http.StatusServiceUnavailable, "el canal de telegram no está configurado")
		return
	}
	var in struct {
		BotToken   string `json:"botToken"`
		WebhookURL string `json:"webhookUrl"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	token := strings.TrimSpace(in.BotToken)
	if token == "" {
		escribirError(w, http.StatusUnprocessableEntity, "pega el token que te dio BotFather")
		return
	}
	if c.Boveda == nil || !c.Boveda.Configurada() {
		escribirError(w, http.StatusUnprocessableEntity,
			"falta BOVEDA_CLAVE en el servidor: sin ella no puedo guardar el token del bot")
		return
	}

	bot, err := c.Telegram.VerificarToken(r.Context(), token)
	if err != nil {
		escribirError(w, http.StatusUnprocessableEntity, "Telegram rechazó el token: "+err.Error())
		return
	}
	cifrado, err := c.Boveda.Sellar([]byte(token))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude cifrar el token: "+err.Error())
		return
	}

	anterior, _ := c.RepoTelegram.Obtener(r.Context(), proveedorTelegram)
	mismoBot := false
	if len(anterior.TelegramTokenCifrado) > 0 {
		if claro, errAbrir := c.Boveda.Abrir(anterior.TelegramTokenCifrado); errAbrir == nil {
			mismoBot = strings.TrimSpace(string(claro)) == token
		}
	}

	cfg := repositorios.Canal{
		Proveedor:            proveedorTelegram,
		Habilitado:           true,
		Modo:                 "polling",
		TelegramTokenCifrado: cifrado,
		TelegramBotUsername:  bot.Username,
		TelegramBotName:      bot.Nombre,
	}
	if mismoBot {
		cfg.TelegramAllowedUserID = anterior.TelegramAllowedUserID
		cfg.TelegramAllowedName = anterior.TelegramAllowedName
		cfg.TelegramAllowedUsername = anterior.TelegramAllowedUsername
		cfg.TelegramCandidateID = anterior.TelegramCandidateID
		cfg.TelegramCandidateName = anterior.TelegramCandidateName
		cfg.TelegramCandidateUsername = anterior.TelegramCandidateUsername
		cfg.TelegramPairingCode = anterior.TelegramPairingCode
		cfg.TelegramPairingExpires = anterior.TelegramPairingExpires
	}

	var candidato *transportes.TelegramCandidato
	if cfg.TelegramCandidateID != "" {
		candidato = &transportes.TelegramCandidato{
			ID:       cfg.TelegramCandidateID,
			Nombre:   cfg.TelegramCandidateName,
			Username: cfg.TelegramCandidateUsername,
		}
	}
	expira := time.Time{}
	if cfg.TelegramPairingExpires != nil {
		expira = *cfg.TelegramPairingExpires
	}
	c.Telegram.AplicarConfig(token, bot.Username, bot.Nombre, cfg.TelegramAllowedUserID,
		cfg.TelegramAllowedName, cfg.TelegramAllowedUsername, cfg.TelegramPairingCode,
		expira, candidato)

	if cfg.TelegramAllowedUserID == "" && !c.Telegram.Datos().CodigoActivo {
		if code, cuando, errCodigo := c.Telegram.GenerarCodigo(); errCodigo == nil {
			cfg.TelegramPairingCode = code
			cfg.TelegramPairingExpires = &cuando
			cfg.TelegramCandidateID = ""
			cfg.TelegramCandidateName = ""
			cfg.TelegramCandidateUsername = ""
		}
	}

	if err := c.RepoTelegram.GuardarTelegram(r.Context(), cfg); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el canal: "+err.Error())
		return
	}
	_ = c.Telegram.Arrancar(context.Background())

	respuesta := map[string]any{"channel": c.resumenTelegram(r.Context())}
	if enlace := c.Telegram.EnlaceVinculacion(); enlace != "" {
		respuesta["pairingUrl"] = enlace
	}
	escribirJSON(w, http.StatusOK, respuesta)
}

func (c *ControladorCanales) NuevoCodigoTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegramListo() {
		escribirError(w, http.StatusServiceUnavailable, "el canal de telegram no está configurado")
		return
	}
	cfg, err := c.RepoTelegram.Obtener(r.Context(), proveedorTelegram)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	if !cfg.Habilitado || len(cfg.TelegramTokenCifrado) == 0 {
		escribirError(w, http.StatusConflict, "conecta primero el bot de Telegram")
		return
	}
	if cfg.TelegramAllowedUserID != "" {
		escribirError(w, http.StatusConflict, "Telegram ya está vinculado con una cuenta")
		return
	}

	code, expira, err := c.Telegram.GenerarCodigo()
	if err != nil {
		escribirError(w, http.StatusConflict, err.Error())
		return
	}
	cfg.TelegramPairingCode = code
	cfg.TelegramPairingExpires = &expira
	cfg.TelegramCandidateID = ""
	cfg.TelegramCandidateName = ""
	cfg.TelegramCandidateUsername = ""
	if err := c.RepoTelegram.GuardarTelegram(r.Context(), cfg); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el código: "+err.Error())
		return
	}
	respuesta := map[string]any{"channel": c.resumenTelegram(r.Context())}
	if enlace := c.Telegram.EnlaceVinculacion(); enlace != "" {
		respuesta["pairingUrl"] = enlace
	}
	escribirJSON(w, http.StatusOK, respuesta)
}

func (c *ControladorCanales) ConfirmarTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegramListo() {
		escribirError(w, http.StatusServiceUnavailable, "el canal de telegram no está configurado")
		return
	}
	candidato := c.Telegram.Datos().Candidato
	if candidato == nil || strings.TrimSpace(candidato.ID) == "" {
		escribirError(w, http.StatusConflict,
			"no hay una cuenta pendiente: abre el enlace del bot y pulsa Start antes de confirmar")
		return
	}
	c.guardarPermitidoTelegram(w, r, candidato.ID, candidato.Nombre, candidato.Username)
}

func (c *ControladorCanales) GuardarUsuarioTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegramListo() {
		escribirError(w, http.StatusServiceUnavailable, "el canal de telegram no está configurado")
		return
	}
	var in struct {
		AllowedUserID string `json:"allowedUserId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	id := strings.TrimSpace(in.AllowedUserID)
	if _, err := strconv.ParseInt(id, 10, 64); err != nil || len(id) > 16 {
		escribirError(w, http.StatusUnprocessableEntity, "el id de usuario de Telegram no es válido")
		return
	}
	nombre, username, _ := c.Telegram.UsuarioDeID(r.Context(), id)
	c.guardarPermitidoTelegram(w, r, id, nombre, username)
}

func (c *ControladorCanales) guardarPermitidoTelegram(w http.ResponseWriter, r *http.Request, id, nombre, username string) {
	cfg, err := c.RepoTelegram.Obtener(r.Context(), proveedorTelegram)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	cfg.TelegramAllowedUserID = id
	cfg.TelegramAllowedName = nombre
	cfg.TelegramAllowedUsername = username
	cfg.TelegramCandidateID = ""
	cfg.TelegramCandidateName = ""
	cfg.TelegramCandidateUsername = ""
	cfg.TelegramPairingCode = ""
	cfg.TelegramPairingExpires = nil
	if err := c.RepoTelegram.GuardarTelegram(r.Context(), cfg); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar la cuenta: "+err.Error())
		return
	}
	c.Telegram.Permitir(id, nombre, username)
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumenTelegram(r.Context())})
}

func (c *ControladorCanales) BorrarTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegramListo() {
		escribirError(w, http.StatusServiceUnavailable, "el canal de telegram no está configurado")
		return
	}
	_ = c.Telegram.Desvincular(r.Context())
	if err := c.RepoTelegram.Borrar(r.Context(), proveedorTelegram); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar el canal: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"channel": map[string]any{
		"provider":        proveedorTelegram,
		"enabled":         false,
		"mode":            "polling",
		"connectionState": "disconnected",
		"webhookStatus":   "registered",
	}})
}

func (c *ControladorCanales) ReconectarTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegramListo() {
		escribirError(w, http.StatusServiceUnavailable, "el canal de telegram no está configurado")
		return
	}
	cfg, err := c.RepoTelegram.Obtener(r.Context(), proveedorTelegram)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	if len(cfg.TelegramTokenCifrado) == 0 {
		escribirError(w, http.StatusConflict, "conecta primero el bot de Telegram")
		return
	}
	if c.Boveda == nil || !c.Boveda.Configurada() {
		escribirError(w, http.StatusUnprocessableEntity, "falta BOVEDA_CLAVE en el servidor")
		return
	}
	token, err := c.Boveda.Abrir(cfg.TelegramTokenCifrado)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir el token del bot: "+err.Error())
		return
	}
	if bot, err := c.Telegram.VerificarToken(r.Context(), string(token)); err != nil {
		escribirError(w, http.StatusUnprocessableEntity, "Telegram rechazó el token guardado: "+err.Error())
		return
	} else {
		cfg.TelegramBotUsername = bot.Username
		cfg.TelegramBotName = bot.Nombre
	}
	_ = c.Telegram.Detener(r.Context())
	var candidato *transportes.TelegramCandidato
	if cfg.TelegramCandidateID != "" {
		candidato = &transportes.TelegramCandidato{
			ID:       cfg.TelegramCandidateID,
			Nombre:   cfg.TelegramCandidateName,
			Username: cfg.TelegramCandidateUsername,
		}
	}
	expira := time.Time{}
	if cfg.TelegramPairingExpires != nil {
		expira = *cfg.TelegramPairingExpires
	}
	c.Telegram.AplicarConfig(string(token), cfg.TelegramBotUsername, cfg.TelegramBotName,
		cfg.TelegramAllowedUserID, cfg.TelegramAllowedName, cfg.TelegramAllowedUsername,
		cfg.TelegramPairingCode, expira, candidato)
	if err := c.Telegram.Arrancar(context.Background()); err != nil {
		escribirError(w, http.StatusConflict, "no pude arrancar Telegram: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumenTelegram(r.Context())})
}

// SincronizarTelegram enciende el polling al arrancar si el dueño ya había
// conectado el bot. No llama a getMe: si el token cambió o la red falla, el
// error se ve en la tarjeta y se puede reintentar desde Reconectar.
func (c *ControladorCanales) SincronizarTelegram(ctx context.Context) {
	if !c.telegramListo() {
		return
	}
	cfg, err := c.RepoTelegram.Obtener(ctx, proveedorTelegram)
	if err != nil {
		slog.Warn("no pude leer el canal de telegram", "error", err)
		return
	}
	if !cfg.Habilitado || len(cfg.TelegramTokenCifrado) == 0 {
		return
	}
	if c.Boveda == nil || !c.Boveda.Configurada() {
		slog.Warn("telegram guardado pero falta BOVEDA_CLAVE: no puedo abrir el token")
		return
	}
	token, err := c.Boveda.Abrir(cfg.TelegramTokenCifrado)
	if err != nil {
		slog.Warn("no pude abrir el token de telegram", "error", err)
		return
	}
	var candidato *transportes.TelegramCandidato
	if cfg.TelegramCandidateID != "" {
		candidato = &transportes.TelegramCandidato{
			ID:       cfg.TelegramCandidateID,
			Nombre:   cfg.TelegramCandidateName,
			Username: cfg.TelegramCandidateUsername,
		}
	}
	expira := time.Time{}
	if cfg.TelegramPairingExpires != nil {
		expira = *cfg.TelegramPairingExpires
	}
	c.Telegram.AplicarConfig(string(token), cfg.TelegramBotUsername, cfg.TelegramBotName,
		cfg.TelegramAllowedUserID, cfg.TelegramAllowedName, cfg.TelegramAllowedUsername,
		cfg.TelegramPairingCode, expira, candidato)
	if err := c.Telegram.Arrancar(ctx); err != nil {
		slog.Warn("telegram no arrancó", "error", err)
		return
	}
	slog.Info("telegram listo", "bot", cfg.TelegramBotUsername, "emparejado", cfg.TelegramAllowedUserID != "")
}
