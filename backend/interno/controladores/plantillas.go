package controladores

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// Las plantillas de WhatsApp: alta, edición y envío desde la bandeja.

type ControladorPlantillas struct {
	Plantillas *servicios.ServicioPlantillas
}

func vistaPlantilla(p modelos.PlantillaWhatsApp) map[string]any {
	return map[string]any{
		"id":        p.ID,
		"nombre":    p.Nombre,
		"idioma":    p.Idioma,
		"categoria": p.Categoria,
		"cuerpo":    p.Cuerpo,
		"variables": p.Variables,
		"estado":    p.Estado,
		"metaId":    p.MetaID,
		"creado":    p.Creado.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// Rutas registra las plantillas y el envío de una plantilla a un chat.
func (c *ControladorPlantillas) Rutas(r chi.Router) {
	r.Get("/api/plantillas", c.Listar)
	r.Post("/api/plantillas", c.Crear)
	r.Delete("/api/plantillas/{id}", c.Borrar)
	r.Post("/api/bandeja/{jid}/plantilla", c.Enviar)
}

func (c *ControladorPlantillas) Listar(w http.ResponseWriter, r *http.Request) {
	if c.Plantillas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin plantillas")
		return
	}
	lista, err := c.Plantillas.Listar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	vistas := make([]map[string]any, 0, len(lista))
	for _, p := range lista {
		vistas = append(vistas, vistaPlantilla(p))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"plantillas": vistas})
}

func (c *ControladorPlantillas) Crear(w http.ResponseWriter, r *http.Request) {
	if c.Plantillas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin plantillas")
		return
	}
	var entrada struct {
		Nombre    string `json:"nombre"`
		Cuerpo    string `json:"cuerpo"`
		Categoria string `json:"categoria"`
		Estado    string `json:"estado"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	plantilla, err := c.Plantillas.Crear(r.Context(), entrada.Nombre, entrada.Cuerpo,
		entrada.Categoria, entrada.Estado)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, vistaPlantilla(plantilla))
}

func (c *ControladorPlantillas) Borrar(w http.ResponseWriter, r *http.Request) {
	if c.Plantillas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin plantillas")
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "id")), 10, 64)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return
	}
	if err := c.Plantillas.Borrar(r.Context(), id); err != nil {
		escribirError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Enviar manda una plantilla a un chat. Es la salida cuando la ventana de 24
// horas está cerrada.
func (c *ControladorPlantillas) Enviar(w http.ResponseWriter, r *http.Request) {
	if c.Plantillas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin plantillas")
		return
	}
	var entrada struct {
		PlantillaID int64    `json:"plantillaId"`
		Variables   []string `json:"variables"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if entrada.PlantillaID == 0 {
		escribirError(w, http.StatusBadRequest, "falta la plantilla")
		return
	}
	msgID, err := c.Plantillas.Enviar(r.Context(), jidDe(r), entrada.PlantillaID, entrada.Variables)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"msgId": msgID})
}
