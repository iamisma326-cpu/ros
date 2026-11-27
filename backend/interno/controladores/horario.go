package controladores

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// El horario de atención: cuándo el negocio abre y qué se le dice al cliente
// cuando está cerrado.

type ControladorHorario struct {
	Repo    *repositorios.RepoHorarios
	OwnerID string
}

func (c *ControladorHorario) dueno() string {
	if c.OwnerID == "" {
		return "dueno"
	}
	return c.OwnerID
}

func (c *ControladorHorario) Rutas(r chi.Router) {
	r.Get("/api/horario", c.Leer)
	r.Put("/api/horario", c.Guardar)
}

func vistaHorario(h modelos.HorarioDeAtencion) map[string]any {
	return map[string]any{
		"activo":  h.Activo,
		"zona":    h.Zona,
		"dias":    h.Dias,
		"desde":   h.Desde,
		"hasta":   h.Hasta,
		"mensaje": h.Mensaje,
	}
}

func (c *ControladorHorario) Leer(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin horario")
		return
	}
	h, err := c.Repo.Leer(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, vistaHorario(h))
}

func (c *ControladorHorario) Guardar(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin horario")
		return
	}
	var entrada struct {
		Activo  bool   `json:"activo"`
		Zona    string `json:"zona"`
		Dias    []int  `json:"dias"`
		Desde   string `json:"desde"`
		Hasta   string `json:"hasta"`
		Mensaje string `json:"mensaje"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	for _, dia := range entrada.Dias {
		if dia < 0 || dia > 6 {
			escribirError(w, http.StatusBadRequest, "los días van de 0 (domingo) a 6 (sábado)")
			return
		}
	}
	if entrada.Activo && strings.TrimSpace(entrada.Mensaje) == "" {
		// sin mensaje, cerrar sería dejar al cliente hablando solo
		escribirError(w, http.StatusBadRequest,
			"para activar el horario hace falta el mensaje de fuera de horario")
		return
	}
	h, err := c.Repo.Guardar(r.Context(), modelos.HorarioDeAtencion{
		OwnerID: c.dueno(), Activo: entrada.Activo, Zona: entrada.Zona,
		Dias: entrada.Dias, Desde: entrada.Desde, Hasta: entrada.Hasta,
		Mensaje: entrada.Mensaje,
	})
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, vistaHorario(h))
}
