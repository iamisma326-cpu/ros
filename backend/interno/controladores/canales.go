package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/transportes"
)

const proveedorWhatsApp = "whatsapp"

const vigenciaQR = 25 * time.Second

type SelectorDeTransporte interface {
	Activo() string
	Elegir(nombre string) error
	Disponibles() []transportes.TransporteDisponible
}

type ControladorCanales struct {
	WA                canal.Transporte
	Transportes       SelectorDeTransporte
	GuardarTransporte func(ctx context.Context, nombre string) error
	MetaFaltantes     []string
	Buffer            *canal.BufferQR
	Vincula           func(*http.Request) error
	Repo              *repositorios.RepoCanales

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

	r.Get("/api/channel-settings/whatsapp/pairing", c.EstadoEnlace)
	r.Post("/api/channel-settings/whatsapp/pairing", c.ReanudarEnlace)
	r.Delete("/api/channel-settings/whatsapp/pairing", c.CancelarEnlace)
}

func (c *ControladorCanales) Lista(w http.ResponseWriter, r *http.Request) {
	e := c.WA.Estado()
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	estado := "setup_required"
	if cfg.Habilitado || e.Vinculado || e.Conectado {
		estado = "configured"
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"channels": []map[string]any{{
			"provider":  proveedorWhatsApp,
			"status":    estado,
			"missing":   []string{},
			"available": true,
		}},
		"error": nil,
	})
}

func (c *ControladorCanales) Ajustes(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"ready":    true,
		"channels": []map[string]any{c.resumen(cfg)},
	})
}

func (c *ControladorCanales) Guardar(w http.ResponseWriter, r *http.Request) {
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
			"este despliegue vincula whatsapp por QR (whatsmeow); la API de meta se configura con TRANSPORTE_WA=meta")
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
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumen(cfg)})
}

func (c *ControladorCanales) Borrar(w http.ResponseWriter, r *http.Request) {
	if chi.URLParam(r, "proveedor") != proveedorWhatsApp {
		escribirError(w, http.StatusNotFound, "canal desconocido")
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
	if chi.URLParam(r, "proveedor") != proveedorWhatsApp {
		escribirError(w, http.StatusNotFound, "canal desconocido")
		return
	}
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	c.detenerVinculacion()
	c.Buffer.Limpiar()
	c.pedirQR(r, true)
	escribirJSON(w, http.StatusOK, map[string]any{"channel": c.resumen(cfg)})
}

func (c *ControladorCanales) EstadoEnlace(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.Repo.Obtener(r.Context(), proveedorWhatsApp)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el canal: "+err.Error())
		return
	}
	e := c.WA.Estado()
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
	escribirJSON(w, http.StatusOK, c.enlaceDe(c.WA.Estado(), true))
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

func (c *ControladorCanales) resumen(cfg repositorios.Canal) map[string]any {
	e := c.WA.Estado()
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

func (c *ControladorCanales) enlaceDe(e canal.Estado, habilitado bool) map[string]any {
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
	if !tieneTransporte(disponibles, "meta") {
		disponibles = append(disponibles, map[string]any{
			"id":        "meta",
			"label":     "API de WhatsApp (Meta)",
			"available": false,
			"reason":    motivoDeMeta(c.MetaFaltantes),
		})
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
	if elegido == "meta" && len(c.MetaFaltantes) > 0 {
		escribirError(w, http.StatusConflict, motivoDeMeta(c.MetaFaltantes))
		return
	}
	if err := c.Transportes.Elegir(elegido); err != nil {
		escribirError(w, http.StatusConflict, err.Error())
		return
	}
	if c.GuardarTransporte != nil {
		if err := c.GuardarTransporte(r.Context(), elegido); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude guardar la eleccion: "+err.Error())
			return
		}
	}
	c.VerTransporte(w, r)
}

func tieneTransporte(lista []map[string]any, id string) bool {
	for _, item := range lista {
		if item["id"] == id {
			return true
		}
	}
	return false
}

func motivoDeMeta(faltan []string) string {
	if len(faltan) == 0 {
		return ""
	}
	return "faltan variables de configuración: " + strings.Join(faltan, ", ")
}
