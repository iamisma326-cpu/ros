// webhook de meta: las dos rutas que la cloud api necesita.
//
// estas dos rutas NO llevan el token del crm, y es a proposito: quien llama
// es meta, que no lo tiene. la autenticidad la da la firma hmac del cuerpo,
// no un bearer. el GET si compara un token, pero es el de verificacion
// (WHATSAPP_VERIFY_TOKEN), distinto del TOKEN_CRM.
package controladores

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"crm-wa/backend/interno/canal"
)

// ControladorWebhookMeta atiende a meta.
type ControladorWebhookMeta struct {
	// TokenVerificacion es WHATSAPP_VERIFY_TOKEN, el que meta repite en el GET
	TokenVerificacion string
	// SecretoApp es WHATSAPP_APP_SECRET, con el que se firma cada POST
	SecretoApp string
	// Procesar recibe el cuerpo crudo y lo vuelca en la base. es nil si no
	// hay transporte meta activo, y entonces solo se valida la firma
	Procesar func([]byte) error
}

func (c *ControladorWebhookMeta) Rutas(r chi.Router) {
	r.Get("/api/webhooks/whatsapp", c.Verificar)
	r.Post("/api/webhooks/whatsapp", c.Recibir)
}

// Verificar contesta el reto que meta manda una sola vez al guardar la url.
//
// meta espera el challenge en crudo, sin comillas ni json. responder con
// json("123") hace que la verificacion falle aunque el token sea correcto.
func (c *ControladorWebhookMeta) Verificar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	modo := q.Get("hub.mode")
	token := q.Get("hub.verify_token")
	reto := q.Get("hub.challenge")

	if modo != "subscribe" || token == "" || token != c.TokenVerificacion {
		slog.Warn("verificacion de webhook rechazada", "modo", modo, "token_presente", token != "")
		w.WriteHeader(http.StatusForbidden)
		return
	}

	slog.Info("webhook de meta verificado")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, reto)
}

// Recibir acepta un evento. el cuerpo se lee crudo antes de decodificar
// porque la firma se calcula sobre esos bytes exactos: si se parsea y se
// vuelve a serializar, cambia el formato y la comparacion falla siempre.
func (c *ControladorWebhookMeta) Recibir(w http.ResponseWriter, r *http.Request) {
	cuerpo, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer el cuerpo")
		return
	}

	firma := r.Header.Get("X-Hub-Signature-256")
	if !canal.FirmaValida(cuerpo, firma, c.SecretoApp) {
		// 401 y no 400: el cuerpo puede ser perfecto, lo que falta es prueba
		// de que venga de meta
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

	// meta reintenta cualquier respuesta que no sea 200 durante 7 dias. se
	// responde 200 siempre que la firma sea buena, aunque no haya mensajes:
	// un acuse de entrega no es un error y reintentarlo no aporta nada
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok")
}
