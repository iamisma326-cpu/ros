package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

type ControladorMenores struct {
	Prefs     *repositorios.RepoPreferencias
	OwnerID   string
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
}

func (c *ControladorMenores) EnlaceAbierto(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorMenores) CarpetasProtegidas(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"available": false, "paths": []any{}})
}

func (c *ControladorMenores) SacarCarpeta(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"available": false, "paths": []any{}})
}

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

func (c *ControladorMenores) ModeloYaConfigurado(w http.ResponseWriter, _ *http.Request) {
	if !c.LLMListo {
		escribirError(w, http.StatusServiceUnavailable,
			"el modelo se configura en Rous ✨: faltan LLM_MODELO o la clave del proveedor")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"provider": c.Proveedor,
		"model":    c.Modelo,
	})
}

func (c *ControladorMenores) SinTelegram(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"Rous ✨ no tiene canal de telegram: los canales son whatsapp y la web")
}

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

func (c *ControladorComentarios) Informe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Activity any `json:"activity"`
		Errors   any `json:"errors"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in)
	escribirJSON(w, http.StatusOK, map[string]any{
		"id":        "local",
		"content":   "Rous ✨ no envía informes a ningún servidor. Lo que escribas se guarda aquí.",
		"expiresAt": "",
	})
}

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
		"message":      "guardado en privado; no se envía a ningún sitio",
	})
}

func (c *ControladorComentarios) Leer(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"submissionId": chi.URLParam(r, "id"),
		"status":       "submitted",
		"message":      "guardado en privado; no se envía a ningún sitio",
	})
}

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
	if len(comentarios) > 20 {
		comentarios = comentarios[len(comentarios)-20:]
	}
	_, err = c.Prefs.Actualizar(ctx, map[string]any{"comentarios": comentarios})
	return err
}
