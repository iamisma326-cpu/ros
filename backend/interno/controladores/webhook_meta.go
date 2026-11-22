package controladores

import (
	"context"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/canal"
)

type ControladorWebhookMeta struct {
	// Credenciales se consulta en cada peticion: conectar la api oficial desde
	// la interfaz cambia el secreto y el token sin reiniciar el backend.
	Credenciales func(context.Context) (secretoApp, tokenVerificacion string, ok bool)
	Procesar     func([]byte) error
}

func (c *ControladorWebhookMeta) Rutas(r chi.Router) {
	r.Get("/api/webhooks/whatsapp", c.Verificar)
	r.Post("/api/webhooks/whatsapp", c.Recibir)
}

func (c *ControladorWebhookMeta) Verificar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	modo := q.Get("hub.mode")
	token := q.Get("hub.verify_token")
	reto := q.Get("hub.challenge")

	_, esperado, ok := c.credenciales(r.Context())
	if !ok || modo != "subscribe" || token == "" || token != esperado {
		slog.Warn("verificacion de webhook rechazada", "modo", modo, "token_presente", token != "")
		w.WriteHeader(http.StatusForbidden)
		return
	}

	slog.Info("webhook de meta verificado")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, reto)
}

func (c *ControladorWebhookMeta) Recibir(w http.ResponseWriter, r *http.Request) {
	cuerpo, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer el cuerpo")
		return
	}

	secreto, _, ok := c.credenciales(r.Context())
	if !ok || secreto == "" {
		slog.Warn("webhook de meta recibido sin credenciales configuradas")
		escribirError(w, http.StatusServiceUnavailable, "el canal de Meta no esta conectado")
		return
	}

	firma := r.Header.Get("X-Hub-Signature-256")
	if !canal.FirmaValida(cuerpo, firma, secreto) {
		slog.Warn("webhook con firma invalida", "firma_presente", firma != "")
		escribirError(w, http.StatusUnauthorized, "firma invalida")
		return
	}

	if c.Procesar != nil {
		if err := c.Procesar(cuerpo); err != nil {
			escribirError(w, http.StatusBadRequest, "payload invalido")
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok")
}

func (c *ControladorWebhookMeta) credenciales(ctx context.Context) (string, string, bool) {
	if c.Credenciales == nil {
		return "", "", false
	}
	return c.Credenciales(ctx)
}
