package controladores

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorVoz struct {
	Prefs         *repositorios.RepoPreferencias
	Transcripcion *servicios.Transcripcion
}

const sinProveedor = "Rous ✨ todavía no tiene voz: falta un proveedor de transcripción " +
	"(dictar) y uno de síntesis (contestar hablando). no es un fallo de la interfaz"

const sinSintesis = "Rous ✨ ya puede dictar, pero todavía no tiene voz de salida: " +
	"falta un proveedor de síntesis para contestar hablando. no es un fallo de la interfaz"

func (c *ControladorVoz) Rutas(r chi.Router) {
	r.Get("/api/speech", c.Estado)
	r.Patch("/api/speech", c.Guardar)
	r.Post("/api/speech/prepare", c.NoDisponible)
	r.Post("/api/speech/preview", c.NoDisponible)
	r.Post("/api/speech/voices/refresh", c.SinVoces)
}

func (c *ControladorVoz) Estado(w http.ResponseWriter, r *http.Request) {
	modo := "never"
	if c.Prefs != nil {
		if guardadas, err := c.Prefs.Obtener(r.Context()); err == nil {
			if v, ok := guardadas["speechReply"].(string); ok && v != "" {
				modo = v
			}
		}
	}
	transcripcion := c.Transcripcion != nil && c.Transcripcion.Disponible()
	errorVoces := sinProveedor
	if transcripcion {
		errorVoces = sinSintesis
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"transcription": transcripcion,
		"synthesis":     false,
		"voices":        []any{},
		"voicesError":   errorVoces,
		"speechVoice":   nil,
		"speechReply":   modo,
		"local":         map[string]any{"state": "not_downloaded"},
		"localInput":    map[string]any{"state": "not_downloaded"},
	})
}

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

func (c *ControladorVoz) NoDisponible(w http.ResponseWriter, r *http.Request) {
	escribirError(w, http.StatusServiceUnavailable, sinSintesis)
}

func (c *ControladorVoz) SinVoces(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"voices": []any{}, "voicesError": sinSintesis})
}
