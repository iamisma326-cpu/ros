package controladores

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
	"ros/backend/interno/transportes"
)

const proveedorWhatsApp = "whatsapp"

const vigenciaQR = 25 * time.Second

type SelectorDeTransporte interface {
	Activo() string
	Elegir(nombre string) error
	Disponibles() []transportes.TransporteDisponible
	Registrar(nombre string, t canal.Transporte)
	Quitar(nombre string)
	EstadoDe(nombre string) canal.Estado
}

type AlmacenCanales interface {
	Obtener(ctx context.Context, proveedor string) (repositorios.Canal, error)
	Guardar(ctx context.Context, c repositorios.Canal) error
	GuardarMeta(ctx context.Context, c repositorios.Canal) error
	BorrarMeta(ctx context.Context, proveedor string) error
	CambiarModo(ctx context.Context, proveedor, modo string) error
	Borrar(ctx context.Context, proveedor string) error
}

type ControladorCanales struct {
	WA                canal.Transporte
	Transportes       SelectorDeTransporte
	GuardarTransporte func(ctx context.Context, nombre string) error
	Buffer            *canal.BufferQR
	Vincula           func(*http.Request) error
	Repo              AlmacenCanales
	RepoTelegram      AlmacenTelegram
	Telegram          *transportes.Telegram

	// Boveda cifra las credenciales de la api oficial. MetaEntorno es el
	// respaldo de siempre (variables de entorno) para no romper despliegues
	// que ya tenian TRANSPORTE_WA=meta.
	Boveda      *servicios.Boveda
	MetaEntorno transportes.ConfigMeta
	MetaCliente *http.Client

	mu            sync.Mutex
	generando     bool
	ultimoIntento time.Time
}

func (c *ControladorCanales) Rutas(r chi.Router) {
	r.Get("/api/channels", c.Lista)
	r.Get("/api/channel-settings", c.Ajustes)
	r.Put("/api/channel-settings/{proveedor}", c.Guardar)
	r.Delete("/api/channel-settings/{proveedor}", c.Borrar)
	r.Post("/api/channel-settings/{proveedor}/reconnect", c.Reconectar)

	r.Get("/api/channel-settings/whatsapp/transport", c.VerTransporte)
	r.Put("/api/channel-settings/whatsapp/transport", c.CambiarTransporte)

	r.Get("/api/channel-settings/whatsapp/meta", c.EstadoMeta)
	r.Put("/api/channel-settings/whatsapp/meta", c.ConectarMeta)
	r.Delete("/api/channel-settings/whatsapp/meta", c.DesconectarMeta)

	r.Get("/api/channel-settings/whatsapp/pairing", c.EstadoEnlace)
	r.Post("/api/channel-settings/whatsapp/pairing", c.ReanudarEnlace)
	r.Delete("/api/channel-settings/whatsapp/pairing", c.CancelarEnlace)

	r.Post("/api/channel-settings/telegram/pairing", c.NuevoCodigoTelegram)
	r.Post("/api/channel-settings/telegram/confirm", c.ConfirmarTelegram)
	r.Post("/api/channel-settings/telegram/user", c.GuardarUsuarioTelegram)
}

func (c *ControladorCanales) Lista(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	e := c.estadoActivo()
	estado := "setup_required"
	if cfg.Modo == "webhook" {
		if _, lista, _ := c.credencialesMeta(r.Context()); lista && e.Vinculado {
			estado = "configured"
		}
	} else if cfg.Habilitado || e.Vinculado || e.Conectado {
		estado = "configured"
	}
	canales := []map[string]any{{
		"provider":  proveedorWhatsApp,
		"status":    estado,
		"missing":   []string{},
		"available": true,
	}}
	if c.telegramListo() {
		resumen := c.resumenTelegram(r.Context())
		habilitado, _ := resumen["enabled"].(bool)
		estadoTelegram := "setup_required"
		if habilitado {
			estadoTelegram = "configured"
		}
		var motivo any
		if texto, ok := resumen["error"].(string); ok && texto != "" {
			motivo = texto
		}
		canales = append(canales, map[string]any{
			"provider":  proveedorTelegram,
			"status":    estadoTelegram,
			"missing":   []string{},
			"available": true,
			"error":     motivo,
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"channels": canales,
		"error":    nil,
	})
}

func (c *ControladorCanales) Ajustes(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	canales := []map[string]any{c.resumen(r.Context(), cfg)}
	if c.telegramListo() {
		if telegram := c.resumenTelegram(r.Context()); telegram != nil {
			canales = append(canales, telegram)
		}
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"ready":    true,
		"channels": canales,
	})
}

func (c *ControladorCanales) Guardar(w http.ResponseWriter, r *http.Request) {
	if chi.URLParam(r, "proveedor") == proveedorTelegram {
		c.GuardarTelegram(w, r)
		return
	}
	if chi.URLParam(r, "proveedor") != proveedorWhatsApp {
		escribirError(w, http.StatusNotFound, "canal desconocido")
		return
	}
	var in struct {
		Mode            string `json:"mode"`
		AllowedNumber   string `json:"allowedNumber"`
		PolicyConfirmed bool   `json:"policyConfirmed"`
		AccessToken     string `json:"accessToken"`
		PhoneNumberID   string `json:"phoneNumberId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if in.AccessToken != "" || in.PhoneNumberID != "" {
		escribirError(w, http.StatusBadRequest,
			"la API de Meta se conecta con /api/channel-settings/whatsapp/meta, que valida las credenciales antes de guardarlas")
		return
	}
	modo := in.Mode
	if modo != "self-chat" && modo != "bot" {
		modo = "bot"
	}
	cfg := repositorios.Canal{
		Proveedor:       proveedorWhatsApp,
		Habilitado:      true,
		Modo:            "linked",
		EnlaceModo:      modo,
		NumeroPermitido: soloDigitos(in.AllowedNumber),
	}
	if err := c.Repo.Guardar(r.Context(), cfg); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el canal: "+err.Error())
		return
	}
	c.pedirQR(r, true)
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumen(r.Context(), cfg)})
}

func (c *ControladorCanales) Borrar(w http.ResponseWriter, r *http.Request) {
	if chi.URLParam(r, "proveedor") == proveedorTelegram {
		c.BorrarTelegram(w, r)
		return
	}
	if chi.URLParam(r, "proveedor") != proveedorWhatsApp {
		escribirError(w, http.StatusNotFound, "canal desconocido")
		return
	}
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	if cfg.Modo == "webhook" {
		c.DesconectarMeta(w, r)
		return
	}
	if d, ok := c.WA.(canal.Desvinculable); ok {
		if err := d.Desvincular(r.Context()); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude desconectar whatsapp: "+err.Error())
			return
		}
	}
	c.detenerVinculacion()
	c.Buffer.Limpiar()
	if err := c.Repo.Borrar(r.Context(), proveedorWhatsApp); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar el canal: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"channel": map[string]any{
		"provider":        proveedorWhatsApp,
		"enabled":         false,
		"mode":            "linked",
		"connectionState": "disconnected",
	}})
}

func (c *ControladorCanales) detenerVinculacion() {
	if v, ok := c.WA.(canal.Vinculable); ok {
		v.DetenerVinculacion()
	}
}

func (c *ControladorCanales) Reconectar(w http.ResponseWriter, r *http.Request) {
	if chi.URLParam(r, "proveedor") == proveedorTelegram {
		c.ReconectarTelegram(w, r)
		return
	}
	if chi.URLParam(r, "proveedor") != proveedorWhatsApp {
		escribirError(w, http.StatusNotFound, "canal desconocido")
		return
	}
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	if cfg.Modo == "webhook" {
		escribirError(w, http.StatusConflict,
			"la conexion oficial no se reconecta por QR: actualiza sus credenciales en la tarjeta de WhatsApp")
		return
	}
	c.detenerVinculacion()
	c.Buffer.Limpiar()
	c.pedirQR(r, true)
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumen(r.Context(), cfg)})
}

func (c *ControladorCanales) EstadoEnlace(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	if cfg.Modo == "webhook" {
		escribirError(w, http.StatusConflict, "el canal usa la API oficial de Meta")
		return
	}
	e := c.estadoDe("whatsmeow")
	if cfg.Habilitado && !e.Vinculado {
		if _, _, hay := c.Buffer.ObtenerDetalle(vigenciaQR); !hay {
			c.pedirQR(r, false)
		}
	}
	escribirJSON(w, http.StatusOK, c.enlaceDe(e, cfg.Habilitado))
}

func (c *ControladorCanales) ReanudarEnlace(w http.ResponseWriter, r *http.Request) {
	c.detenerVinculacion()
	c.Buffer.Limpiar()
	c.pedirQR(r, true)
	escribirJSON(w, http.StatusOK, c.enlaceDe(c.estadoDe("whatsmeow"), true))
}

func (c *ControladorCanales) CancelarEnlace(w http.ResponseWriter, r *http.Request) {
	c.detenerVinculacion()
	c.Buffer.Limpiar()
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorCanales) pedirQR(r *http.Request, forzar bool) {
	if c.Vincula == nil {
		return
	}
	c.mu.Lock()
	if c.generando || (!forzar && time.Since(c.ultimoIntento) < 5*time.Second) {
		c.mu.Unlock()
		return
	}
	c.generando = true
	c.ultimoIntento = time.Now()
	c.mu.Unlock()

	copia := r.Clone(context.Background())
	go func() {
		defer func() {
			c.mu.Lock()
			c.generando = false
			c.mu.Unlock()
		}()
		_ = c.Vincula(copia)
	}()
}

func (c *ControladorCanales) resumen(ctx context.Context, cfg repositorios.Canal) map[string]any {
	if cfg.Modo == "webhook" {
		return c.resumenMeta(ctx, cfg)
	}

	e := c.estadoDe("whatsmeow")
	enlace := c.enlaceDe(e, cfg.Habilitado)
	salida := map[string]any{
		"provider":        proveedorWhatsApp,
		"enabled":         cfg.Habilitado,
		"mode":            "linked",
		"connectionState": enlace["state"],
	}
	if cfg.EnlaceModo != "" {
		salida["linkMode"] = cfg.EnlaceModo
	}
	if numero, ok := enlace["accountHandle"]; ok {
		salida["accountHandle"] = numero
		salida["accountName"] = numero
	}
	return salida
}

func (c *ControladorCanales) resumenMeta(ctx context.Context, cfg repositorios.Canal) map[string]any {
	meta, lista, _ := c.credencialesMeta(ctx)
	e := c.estadoDe("meta")
	conectado := lista && e.Vinculado && e.Conectado
	phoneNumberID := cfg.MetaPhoneNumberID
	if phoneNumberID == "" {
		phoneNumberID = meta.IDNumero
	}
	salida := map[string]any{
		"provider":        proveedorWhatsApp,
		"enabled":         lista,
		"mode":            "webhook",
		"connectionState": "disconnected",
		"phoneNumberId":   phoneNumberID,
		"wabaId":          cfg.MetaWABAID,
	}
	if conectado {
		salida["connectionState"] = "connected"
	}
	if cfg.MetaNumero != "" {
		salida["accountHandle"] = cfg.MetaNumero
		salida["accountName"] = cfg.MetaNombre
	}
	if lista && meta.TokenWebhook != "" {
		salida["verifyToken"] = meta.TokenWebhook
	}
	return salida
}

func (c *ControladorCanales) enlaceDe(e canal.Estado, habilitado bool) map[string]any {
	if c.Buffer == nil {
		return traducirEnlace(e, "", time.Time{}, false)
	}
	codigo, momento, hayQR := c.Buffer.ObtenerDetalle(vigenciaQR)
	salida := traducirEnlace(e, codigo, momento, hayQR)
	if !habilitado && !e.Vinculado {
		salida = map[string]any{"pairingId": proveedorWhatsApp, "state": "disconnected"}
	}
	return salida
}

func traducirEnlace(e canal.Estado, codigo string, momento time.Time, hayQR bool) map[string]any {
	salida := map[string]any{"pairingId": proveedorWhatsApp}
	switch {
	case e.Vinculado && e.Conectado:
		salida["state"] = "connected"
		siHayNumero(salida, e.Numero)
	case e.Vinculado:
		salida["state"] = "disconnected"
		siHayNumero(salida, e.Numero)
	case strings.Contains(strings.ToLower(e.UltimoError), "sesion cerrada"):
		salida["state"] = "logged_out"
		salida["error"] = e.UltimoError
	case e.UltimoError != "":
		salida["state"] = "failed"
		salida["error"] = e.UltimoError
	case hayQR && codigo != "":
		salida["state"] = "awaiting_scan"
		salida["qr"] = codigo
		salida["expiresAt"] = momento.Add(vigenciaQR).UTC().Format(time.RFC3339)
	default:
		salida["state"] = "connecting"
	}
	return salida
}

func siHayNumero(salida map[string]any, numero string) {
	if numero == "" {
		return
	}
	visible := "+" + strings.TrimPrefix(numero, "+")
	salida["accountHandle"] = visible
	salida["accountName"] = visible
}

func soloDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (c *ControladorCanales) VerTransporte(w http.ResponseWriter, r *http.Request) {
	activo := ""
	disponibles := []map[string]any{}
	if c.Transportes != nil {
		activo = c.Transportes.Activo()
		for _, d := range c.Transportes.Disponibles() {
			disponibles = append(disponibles, map[string]any{
				"id":        d.ID,
				"label":     d.Etiqueta,
				"available": d.Disponible,
				"reason":    d.Motivo,
			})
		}
	}
	_, metaLista, _ := c.credencialesMeta(r.Context())
	meta := map[string]any{
		"id":        "meta",
		"label":     "API de WhatsApp (Meta)",
		"available": metaLista,
		"reason":    "",
	}
	if !metaLista {
		meta["reason"] = "Conecta las credenciales de tu app de Meta para activarlo"
	}
	reemplazado := false
	for i, item := range disponibles {
		if item["id"] == "meta" {
			disponibles[i] = meta
			reemplazado = true
			break
		}
	}
	if !reemplazado {
		disponibles = append(disponibles, meta)
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"active":     activo,
		"transports": disponibles,
	})
}

func (c *ControladorCanales) CambiarTransporte(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Transport string `json:"transport"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	elegido := strings.TrimSpace(in.Transport)
	if elegido != "whatsmeow" && elegido != "meta" {
		escribirError(w, http.StatusBadRequest, "transporte invalido: usa whatsmeow o meta")
		return
	}
	if c.Transportes == nil {
		escribirError(w, http.StatusServiceUnavailable, "los transportes no estan configurados")
		return
	}
	if elegido == "meta" {
		meta, lista, err := c.credencialesMeta(r.Context())
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude leer las credenciales de Meta: "+err.Error())
			return
		}
		if !lista {
			escribirError(w, http.StatusConflict,
				"conecta primero las credenciales de la API de Meta (ID del numero, cuenta WABA y token)")
			return
		}
		if err := c.Transportes.Elegir("meta"); err != nil {
			if err := c.registrarMeta(r.Context(), meta); err != nil {
				escribirError(w, http.StatusConflict, "no pude iniciar el transporte de Meta: "+err.Error())
				return
			}
			if err := c.Transportes.Elegir("meta"); err != nil {
				escribirError(w, http.StatusConflict, err.Error())
				return
			}
		}
		if c.Repo != nil {
			if err := c.Repo.CambiarModo(r.Context(), proveedorWhatsApp, "webhook"); err != nil {
				escribirError(w, http.StatusInternalServerError, "no pude guardar el modo del canal: "+err.Error())
				return
			}
		}
	} else {
		if c.Repo != nil {
			if err := c.Repo.CambiarModo(r.Context(), proveedorWhatsApp, "linked"); err != nil {
				escribirError(w, http.StatusInternalServerError, "no pude guardar el modo del canal: "+err.Error())
				return
			}
		}
		if err := c.Transportes.Elegir(elegido); err != nil {
			escribirError(w, http.StatusConflict, err.Error())
			return
		}
		// Si el dueno vuelve al QR, el webhook de Meta deja de alimentar la
		// bandeja: los mensajes que lleguen por ahi se responderian desde el
		// otro transporte. Se vuelve a registrar al elegir meta otra vez.
		c.Transportes.Quitar("meta")
	}
	if c.GuardarTransporte != nil {
		if err := c.GuardarTransporte(r.Context(), elegido); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude guardar la eleccion: "+err.Error())
			return
		}
	}
	c.VerTransporte(w, r)
}

func (c *ControladorCanales) EstadoMeta(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumenMeta(r.Context(), cfg)})
}

type credencialesMetaIn struct {
	PhoneNumberID string `json:"phoneNumberId"`
	WABAID        string `json:"wabaId"`
	AccessToken   string `json:"accessToken"`
	AppSecret     string `json:"appSecret"`
	VerifyToken   string `json:"verifyToken"`
}

func (c *ControladorCanales) ConectarMeta(w http.ResponseWriter, r *http.Request) {
	var in credencialesMetaIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	phone := soloDigitos(strings.TrimSpace(in.PhoneNumberID))
	waba := soloDigitos(strings.TrimSpace(in.WABAID))
	token := strings.TrimSpace(in.AccessToken)
	secreto := strings.TrimSpace(in.AppSecret)
	verificar := strings.TrimSpace(in.VerifyToken)

	if len(phone) < 5 {
		escribirError(w, http.StatusUnprocessableEntity, "el ID del numero de telefono no parece valido")
		return
	}
	if len(waba) < 5 {
		escribirError(w, http.StatusUnprocessableEntity, "el ID de la cuenta de WhatsApp Business (WABA) no parece valido")
		return
	}
	if len(token) < 20 {
		escribirError(w, http.StatusUnprocessableEntity, "el token de acceso no parece valido")
		return
	}
	if len(secreto) < 8 {
		escribirError(w, http.StatusUnprocessableEntity,
			"falta el secreto de la app de Meta: sin el no se pueden validar los mensajes que llegan")
		return
	}
	if verificar == "" {
		verificar = c.MetaEntorno.TokenWebhook
	}
	if verificar == "" {
		generado, err := tokenDeVerificacion()
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude generar el token de verificacion")
			return
		}
		verificar = generado
	}
	if !tokenDeVerificacionValido(verificar) {
		escribirError(w, http.StatusUnprocessableEntity,
			"el token de verificacion debe tener entre 16 y 256 letras, digitos, guiones o guiones bajos")
		return
	}
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "el canal no esta configurado")
		return
	}
	if c.Boveda == nil || !c.Boveda.Configurada() {
		escribirError(w, http.StatusUnprocessableEntity,
			"falta BOVEDA_CLAVE en el servidor: sin ella no puedo guardar el token cifrado")
		return
	}

	cfgMeta := transportes.ConfigMeta{
		TokenAcceso:  token,
		SecretoApp:   secreto,
		IDNumero:     phone,
		TokenWebhook: verificar,
		VersionGraph: c.MetaEntorno.VersionGraph,
		URLGraph:     c.MetaEntorno.URLGraph,
	}

	datos, err := transportes.ValidarCredencialesMeta(r.Context(), c.MetaCliente, cfgMeta, waba)
	if err != nil {
		escribirError(w, http.StatusUnprocessableEntity, "Meta rechazo la conexion: "+err.Error())
		return
	}

	tokenCifrado, err := c.Boveda.Sellar([]byte(token))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude cifrar el token: "+err.Error())
		return
	}
	secretoCifrado, err := c.Boveda.Sellar([]byte(secreto))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude cifrar el secreto de la app: "+err.Error())
		return
	}
	verificarCifrado, err := c.Boveda.Sellar([]byte(verificar))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude cifrar el token de verificacion: "+err.Error())
		return
	}

	numero := transportes.NumeroMetaNormalizado(datos.NumeroVisible)
	nombre := strings.TrimSpace(datos.NombreVerificado)
	if nombre == "" {
		nombre = datos.NumeroVisible
	}

	cfg := repositorios.Canal{
		Proveedor:             proveedorWhatsApp,
		Modo:                  "webhook",
		MetaPhoneNumberID:     phone,
		MetaWABAID:            waba,
		MetaTokenCifrado:      tokenCifrado,
		MetaSecretoAppCifrado: secretoCifrado,
		MetaVerificarCifrado:  verificarCifrado,
		MetaNumero:            numero,
		MetaNombre:            nombre,
	}
	if err := c.Repo.GuardarMeta(r.Context(), cfg); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar las credenciales: "+err.Error())
		return
	}
	if err := c.registrarMeta(r.Context(), cfgMeta); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude iniciar el transporte de Meta: "+err.Error())
		return
	}
	if err := c.activarMeta(r.Context()); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude activar la API de Meta: "+err.Error())
		return
	}

	respuesta := map[string]any{}
	if err := transportes.SuscribirAppMeta(r.Context(), c.MetaCliente, cfgMeta, waba); err != nil {
		slog.Warn("no pude suscribir la app de meta a la WABA", "error", err)
		respuesta["warning"] = "La credencial quedo validada, pero Meta no confirmo la suscripcion del webhook: " +
			err.Error() + ". Suscribe la app a los mensajes desde el panel de Meta."
	}

	guardado, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		guardado = cfg
	}
	respuesta["channel"] = c.resumenMeta(r.Context(), guardado)
	escribirJSON(w, http.StatusOK, respuesta)
}

func (c *ControladorCanales) DesconectarMeta(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "el canal no esta configurado")
		return
	}
	if err := c.Repo.BorrarMeta(r.Context(), proveedorWhatsApp); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar las credenciales: "+err.Error())
		return
	}
	if c.Transportes != nil {
		c.Transportes.Quitar("meta")
		if err := c.Transportes.Elegir("whatsmeow"); err == nil && c.GuardarTransporte != nil {
			if err := c.GuardarTransporte(r.Context(), "whatsmeow"); err != nil {
				slog.Warn("no pude recordar el transporte whatsmeow", "error", err)
			}
		}
	}
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumen(r.Context(), cfg)})
}

// SincronizarMeta enciende el transporte oficial al arrancar si hay
// credenciales guardadas o en el entorno. No lo activa: de eso se encarga la
// preferencia del dueno en main.
func (c *ControladorCanales) SincronizarMeta(ctx context.Context) {
	cfg, lista, err := c.credencialesMeta(ctx)
	if err != nil {
		slog.Warn("no pude leer las credenciales de meta", "error", err)
		return
	}
	if !lista {
		return
	}
	if err := c.registrarMeta(ctx, cfg); err != nil {
		slog.Warn("el transporte meta no arranco", "error", err)
		return
	}
	slog.Info("transporte meta listo", "numero_id", cfg.IDNumero)
}

// CredencialesWebhook devuelve el secreto de la app y el token de verificacion
// que estan en vigor. El webhook los pide en cada peticion para que un cambio
// de credenciales no exija reiniciar.
func (c *ControladorCanales) CredencialesWebhook(ctx context.Context) (string, string, bool) {
	if c.Transportes != nil && c.Transportes.Activo() != "meta" {
		return "", "", false
	}
	cfg, lista, err := c.credencialesMeta(ctx)
	if err != nil || !lista {
		return "", "", false
	}
	return cfg.SecretoApp, cfg.TokenWebhook, true
}

func (c *ControladorCanales) credencialesMeta(ctx context.Context) (transportes.ConfigMeta, bool, error) {
	if c.Repo != nil && c.Boveda != nil && c.Boveda.Configurada() {
		cfg, err := c.Repo.Obtener(ctx, proveedorWhatsApp)
		if err != nil {
			return transportes.ConfigMeta{}, false, err
		}
		if cfg.MetaPhoneNumberID != "" && len(cfg.MetaTokenCifrado) > 0 &&
			len(cfg.MetaSecretoAppCifrado) > 0 && len(cfg.MetaVerificarCifrado) > 0 {
			token, err := c.Boveda.Abrir(cfg.MetaTokenCifrado)
			if err != nil {
				return transportes.ConfigMeta{}, false, err
			}
			secreto, err := c.Boveda.Abrir(cfg.MetaSecretoAppCifrado)
			if err != nil {
				return transportes.ConfigMeta{}, false, err
			}
			verificar, err := c.Boveda.Abrir(cfg.MetaVerificarCifrado)
			if err != nil {
				return transportes.ConfigMeta{}, false, err
			}
			return transportes.ConfigMeta{
				TokenAcceso:  string(token),
				SecretoApp:   string(secreto),
				IDNumero:     cfg.MetaPhoneNumberID,
				TokenWebhook: string(verificar),
				VersionGraph: c.MetaEntorno.VersionGraph,
				URLGraph:     c.MetaEntorno.URLGraph,
			}, true, nil
		}
	}
	entorno := c.MetaEntorno
	if entorno.TokenAcceso != "" && entorno.IDNumero != "" &&
		entorno.SecretoApp != "" && entorno.TokenWebhook != "" {
		return entorno, true, nil
	}
	return transportes.ConfigMeta{}, false, nil
}

func (c *ControladorCanales) registrarMeta(ctx context.Context, cfg transportes.ConfigMeta) error {
	if c.Transportes == nil {
		return nil
	}
	meta := transportes.NuevoWhatsAppMeta(cfg)
	if err := meta.Arrancar(ctx); err != nil {
		return err
	}
	c.Transportes.Registrar("meta", meta)
	return nil
}

func (c *ControladorCanales) activarMeta(ctx context.Context) error {
	if c.Transportes == nil {
		return nil
	}
	if err := c.Transportes.Elegir("meta"); err != nil {
		return err
	}
	if c.GuardarTransporte != nil {
		return c.GuardarTransporte(ctx, "meta")
	}
	return nil
}

func (c *ControladorCanales) estadoActivo() canal.Estado {
	if c.Transportes == nil {
		if c.WA == nil {
			return canal.Estado{}
		}
		return c.WA.Estado()
	}
	return c.Transportes.EstadoDe(c.Transportes.Activo())
}

func (c *ControladorCanales) estadoDe(nombre string) canal.Estado {
	if c.Transportes == nil {
		if c.WA == nil {
			return canal.Estado{}
		}
		return c.WA.Estado()
	}
	return c.Transportes.EstadoDe(nombre)
}

func tokenDeVerificacion() (string, error) {
	crudo := make([]byte, 24)
	if _, err := rand.Read(crudo); err != nil {
		return "", err
	}
	return hex.EncodeToString(crudo), nil
}

func tokenDeVerificacionValido(s string) bool {
	if len(s) < 16 || len(s) > 256 {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}
