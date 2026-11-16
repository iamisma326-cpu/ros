// voz: transcripción y síntesis.
//
// ros todavía no tiene proveedor de voz: ni STT para dictar, ni TTS para
// contestar hablando. en vez de un 404 (que deja el micrófono pintado y roto),
// /api/speech dice la verdad —transcription:false, synthesis:false, sin
// voces— y la interfaz esconde el micrófono sola. las rutas de acción explican
// por qué no se puede, en vez de fingir que preparan algo.
package controladores

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

// ControladorVoz sirve /api/speech.
type ControladorVoz struct {
	// Prefs guarda la voz elegida y el modo de respuesta hablada, para que la
	// pantalla no pierda lo que el dueño configuró cuando haya proveedor.
	Prefs *repositorios.RepoPreferencias
}

const sinProveedor = "Rous ✨ todavía no tiene voz: falta un proveedor de transcripción " +
	"(dictar) y uno de síntesis (contestar hablando). no es un fallo de la interfaz"

// Rutas registra los endpoints de voz.
func (c *ControladorVoz) Rutas(r chi.Router) {
	r.Get("/api/speech", c.Estado)
	r.Patch("/api/speech", c.Guardar)
	r.Post("/api/speech/prepare", c.NoDisponible)
	r.Post("/api/speech/preview", c.NoDisponible)
	r.Post("/api/speech/voices/refresh", c.SinVoces)
}

// Estado sirve GET /api/speech con la forma completa que espera el cliente: un
// campo ausente deja el ajuste en blanco en vez de en su valor por defecto.
func (c *ControladorVoz) Estado(w http.ResponseWriter, r *http.Request) {
	modo := "never"
	if c.Prefs != nil {
		if guardadas, err := c.Prefs.Obtener(r.Context()); err == nil {
			if v, ok := guardadas["speechReply"].(string); ok && v != "" {
				modo = v
			}
		}
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"transcription": false,
		"synthesis":     false,
		"voices":        []any{},
		"voicesError":   sinProveedor,
		"speechVoice":   nil,
		"speechReply":   modo,
		"local":         map[string]any{"state": "not_downloaded"},
		"localInput":    map[string]any{"state": "not_downloaded"},
	})
}

// Guardar sirve PATCH /api/speech: acepta la voz y el modo aunque todavía no se
// puedan usar, para no perder la elección cuando llegue el proveedor.
func (c *ControladorVoz) Guardar(w http.ResponseWriter, r *http.Request) {
	var cambio struct {
		SpeechVoice *string `json:"speechVoice"`
		SpeechReply *string `json:"speechReply"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&cambio); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	valores := map[string]any{}
	if cambio.SpeechVoice != nil {
		valores["speechVoice"] = *cambio.SpeechVoice
	}
	if cambio.SpeechReply != nil {
		switch *cambio.SpeechReply {
		case "auto", "voice", "always", "never":
			valores["speechReply"] = *cambio.SpeechReply
		default:
			escribirError(w, http.StatusBadRequest, "modo de voz invalido")
			return
		}
	}
	if len(valores) > 0 && c.Prefs != nil {
		if _, err := c.Prefs.Actualizar(r.Context(), valores); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude guardar: "+err.Error())
			return
		}
	}
	c.Estado(w, r)
}

// NoDisponible es prepare y preview: no hay nada que preparar sin proveedor.
func (c *ControladorVoz) NoDisponible(w http.ResponseWriter, r *http.Request) {
	escribirError(w, http.StatusServiceUnavailable, sinProveedor)
}

// SinVoces es voices/refresh: la lista sigue vacía, y se dice sin error para
// que el botón de refrescar no deje un aviso rojo.
func (c *ControladorVoz) SinVoces(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"voices": []any{}, "voicesError": sinProveedor})
}
