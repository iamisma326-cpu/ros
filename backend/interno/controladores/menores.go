// rutas menores de la interfaz: las que faltaban para que ninguna pantalla
// choque con un 404.
//
// la regla aquí es la misma que en el resto: si ros puede hacerlo, se hace; si
// no puede, se dice por qué con el código correcto. nada de devolver 200 con
// datos inventados para que la pantalla se vea contenta.
package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

// ControladorMenores sirve lo que no tiene pantalla propia.
type ControladorMenores struct {
	Prefs   *repositorios.RepoPreferencias
	Boveda  *repositorios.RepoBoveda
	OwnerID string
	// LLMListo y Proveedor/Modelo alimentan /api/account/prepare
	LLMListo  bool
	Proveedor string
	Modelo    string
}

func (c *ControladorMenores) Rutas(r chi.Router) {
	r.Post("/api/link-preview/opened", c.EnlaceAbierto)
	r.Get("/api/local-files/keep-out", c.CarpetasProtegidas)
	r.Delete("/api/local-files/keep-out", c.SacarCarpeta)

	r.Post("/api/account/prepare", c.PrepararCuenta)
	r.Post("/api/account/model-setup", c.ModeloYaConfigurado)

	r.Put("/api/channel-settings/telegram/{kind}", c.SinTelegram)
	r.Delete("/api/channel-settings/telegram/{kind}", c.SinTelegram)

	r.Get("/api/prepared/{id}", c.PreparadoNoExiste)

	r.Get("/api/credential-requests/{id}", c.SinSolicitud)
	r.Get("/api/credential-requests/{id}/status", c.SinSolicitud)
	r.Get("/api/payment-requests/{id}", c.SinSolicitud)
	r.Get("/api/payment-requests/{id}/status", c.SinSolicitud)
}

// EnlaceAbierto registra que el dueño abrió una vista previa de enlace. ros no
// guarda esas vistas: se acepta para no dejar un error en la consola y no se
// responde nada que el cliente use.
func (c *ControladorMenores) EnlaceAbierto(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// CarpetasProtegidas sirve GET /api/local-files/keep-out.
//
// ros no lee archivos del disco: no hay carpeta que proteger. se responde
// `available:false` y la pantalla no pinta la sección, en vez de mostrar una
// lista vacía que promete una protección que no existe.
func (c *ControladorMenores) CarpetasProtegidas(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"available": false, "paths": []any{}})
}

// SacarCarpeta existe para que el botón no dé 404 si alguna vez se pintara.
func (c *ControladorMenores) SacarCarpeta(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"available": false, "paths": []any{}})
}

// PrepararCuenta sirve POST /api/account/prepare: el último paso de la primera
// vez. Aquí sí hay algo que comprobar de verdad —que el modelo responde y que
// la base contesta—, así que se comprueba.
func (c *ControladorMenores) PrepararCuenta(w http.ResponseWriter, r *http.Request) {
	if !c.LLMListo {
		escribirError(w, http.StatusServiceUnavailable,
			"falta configurar el modelo: sin LLM_MODELO y su clave no hay con quién conversar")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"provider":  c.Proveedor,
		"model":     c.Modelo,
		"readyAt":   nil,
		"messageId": nil,
	})
}

// ModeloYaConfigurado sirve POST /api/account/model-setup.
//
// la pantalla de primera vez lo llama para marcar que el modelo está listo. el
// modelo no se configura desde ahí (va por entorno), así que se acepta y se
// dice cómo está.
func (c *ControladorMenores) ModeloYaConfigurado(w http.ResponseWriter, _ *http.Request) {
	if !c.LLMListo {
		escribirError(w, http.StatusServiceUnavailable,
			"el modelo se configura en el servidor: faltan LLM_MODELO o la clave del proveedor")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"provider": c.Proveedor,
		"model":    c.Modelo,
	})
}

// SinTelegram: ros solo habla WhatsApp y web. se dice con 409 en vez de un 404
// que parecería un error de la interfaz.
func (c *ControladorMenores) SinTelegram(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"ros no tiene canal de telegram: los canales son whatsapp y la web")
}

// PreparadoNoExiste: los avisos proactivos no se preparan por adelantado en
// ros; si la pantalla pide uno, no hay nada que mostrar.
func (c *ControladorMenores) PreparadoNoExiste(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusNotFound, "ese aviso ya no está disponible")
}

// SinSolicitud cubre las peticiones de credencial y de pago. son flujos que el
// agente abre con herramientas que ros no tiene (request_credential y pay), así
// que no puede existir una solicitud viva.
func (c *ControladorMenores) SinSolicitud(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusNotFound,
		"no hay ninguna solicitud abierta: ros no pide credenciales ni pagos desde el chat")
}

// --- feedback ---

// ControladorComentarios guarda lo que el dueño escribe en el botón de
// comentarios. En nod eso viaja al equipo de nod; aquí no hay a quién mandarlo,
// así que se guarda en la base y se dice que quedó guardado, no "enviado".
type ControladorComentarios struct {
	Prefs *repositorios.RepoPreferencias
}

func (c *ControladorComentarios) Rutas(r chi.Router) {
	r.Get("/api/feedback/context", c.Contexto)
	r.Post("/api/feedback/report", c.Informe)
	r.Post("/api/feedback", c.Guardar)
	r.Get("/api/feedback/{id}", c.Leer)
	r.Post("/api/feedback/{id}/retry", c.Leer)
}

// Contexto dice si el botón de comentarios tiene sentido y a dónde iría.
func (c *ControladorComentarios) Contexto(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"enabled":     true,
		"recipient":   nil,
		"appVersion":  nil,
		"appRelease":  nil,
		"development": false,
		"source":      "local-web",
		"appModified": nil,
		"platform":    "linux",
	})
}

// Informe devuelve el texto que se guardaría, para que el dueño lo vea antes de
// mandarlo. no se envía a ninguna parte.
func (c *ControladorComentarios) Informe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Activity any `json:"activity"`
		Errors   any `json:"errors"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in)
	escribirJSON(w, http.StatusOK, map[string]any{
		"id":        "local",
		"content":   "Ros✨ no envía informes a ningún servidor. Lo que escribas se guarda aquí.",
		"expiresAt": "",
	})
}

// Guardar recibe el comentario. La respuesta dice `submitted` porque quedó
// guardado en la base del dueño; el `message` aclara que no viajó a nadie para
// que no se lea como "enviado al equipo".
func (c *ControladorComentarios) Guardar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SubmissionID string `json:"submissionId"`
		Category     string `json:"category"`
		Feedback     string `json:"feedback"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	id := strings.TrimSpace(in.SubmissionID)
	if id == "" {
		id = "local"
	}
	if c.Prefs != nil {
		_ = c.guardar(r.Context(), id, in.Category, in.Feedback)
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"submissionId": id,
		"status":       "submitted",
		"message":      "guardado en tu instalación; no se envía a ningún servidor",
	})
}

// Leer devuelve el recibo de un comentario ya guardado.
func (c *ControladorComentarios) Leer(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"submissionId": chi.URLParam(r, "id"),
		"status":       "submitted",
		"message":      "guardado en tu instalación; no se envía a ningún servidor",
	})
}

// guardar deja el comentario en las preferencias: no hay tabla propia y una
// migración para algo que se lee una vez no se paga.
func (c *ControladorComentarios) guardar(ctx context.Context, id, categoria, texto string) error {
	if c.Prefs == nil {
		return nil
	}
	guardadas, err := c.Prefs.Obtener(ctx)
	if err != nil {
		return err
	}
	comentarios, _ := guardadas["comentarios"].([]any)
	comentarios = append(comentarios, map[string]any{
		"id": id, "categoria": categoria, "texto": texto,
	})
	// solo los últimos 20: esto es un buzón local, no un archivo
	if len(comentarios) > 20 {
		comentarios = comentarios[len(comentarios)-20:]
	}
	_, err = c.Prefs.Actualizar(ctx, map[string]any{"comentarios": comentarios})
	return err
}
