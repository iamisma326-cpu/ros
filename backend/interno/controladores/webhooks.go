package controladores

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Los webhooks de salida: alta, baja, encendido y las últimas entregas.

type ControladorWebhooks struct {
	Webhooks *servicios.ServicioWebhooks
}

func (c *ControladorWebhooks) Rutas(r chi.Router) {
	r.Get("/api/webhooks", c.Listar)
	r.Post("/api/webhooks", c.Crear)
	r.Delete("/api/webhooks/{id}", c.Borrar)
	r.Patch("/api/webhooks/{id}", c.CambiarActivo)
	r.Get("/api/webhooks/{id}/entregas", c.Entregas)
	r.Get("/api/webhooks/eventos", c.Eventos)
}

// vistaWebhook no devuelve el secreto: se manda solo si lo hay, que es lo que
// hace falta para saber que la firma funciona.
func vistaWebhook(w repositorios.Webhook) map[string]any {
	return map[string]any{
		"id":           w.ID,
		"nombre":       w.Nombre,
		"url":          w.URL,
		"eventos":      listaSeguraDeTexto(w.Eventos),
		"activo":       w.Activo,
		"tieneSecreto": w.Secreto != "",
		"creado":       w.Creado.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func (c *ControladorWebhooks) Listar(w http.ResponseWriter, r *http.Request) {
	if c.Webhooks == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin webhooks")
		return
	}
	lista, err := c.Webhooks.Listar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	vistas := make([]map[string]any, 0, len(lista))
	for _, wh := range lista {
		vistas = append(vistas, vistaWebhook(wh))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"webhooks": vistas})
}

func (c *ControladorWebhooks) Eventos(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"eventos": servicios.EventosDeWebhook})
}

func (c *ControladorWebhooks) Crear(w http.ResponseWriter, r *http.Request) {
	if c.Webhooks == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin webhooks")
		return
	}
	var entrada struct {
		Nombre  string   `json:"nombre"`
		URL     string   `json:"url"`
		Eventos []string `json:"eventos"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	creado, err := c.Webhooks.Crear(r.Context(), entrada.Nombre, entrada.URL, entrada.Eventos)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, vistaWebhook(creado))
}

func (c *ControladorWebhooks) Borrar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeWebhook(w, r)
	if !ok || c.Webhooks == nil {
		return
	}
	if err := c.Webhooks.Borrar(r.Context(), id); err != nil {
		escribirError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorWebhooks) CambiarActivo(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeWebhook(w, r)
	if !ok || c.Webhooks == nil {
		return
	}
	var entrada struct {
		Activo bool `json:"activo"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if err := c.Webhooks.CambiarActivo(r.Context(), id, entrada.Activo); err != nil {
		escribirError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorWebhooks) Entregas(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeWebhook(w, r)
	if !ok || c.Webhooks == nil {
		return
	}
	limite, _ := strconv.Atoi(r.URL.Query().Get("limite"))
	entregas, err := c.Webhooks.Entregas(r.Context(), id, limite)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	vistas := make([]map[string]any, 0, len(entregas))
	for _, entrega := range entregas {
		vistas = append(vistas, map[string]any{
			"id":       entrega.ID,
			"evento":   entrega.Evento,
			"estado":   entrega.Estado,
			"intentos": entrega.Intentos,
			"error":    entrega.Error,
			"creado":   entrega.Creado.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{"entregas": vistas})
}

func idDeWebhook(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return 0, false
	}
	return id, true
}
