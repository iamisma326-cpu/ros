package controladores

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las automatizaciones: cuándo se disparan y qué hacen.

type ControladorAutomatizaciones struct {
	Automatizaciones *servicios.ServicioAutomatizaciones
}

func (c *ControladorAutomatizaciones) Rutas(r chi.Router) {
	r.Get("/api/automatizaciones", c.Listar)
	r.Post("/api/automatizaciones", c.Crear)
	r.Patch("/api/automatizaciones/{id}", c.CambiarActivo)
	r.Delete("/api/automatizaciones/{id}", c.Borrar)
	r.Get("/api/automatizaciones/acciones", c.Acciones)
}

func vistaAutomatizacion(a repositorios.Automatizacion) map[string]any {
	vista := map[string]any{
		"id":       a.ID,
		"nombre":   a.Nombre,
		"activo":   a.Activo,
		"palabras": listaSeguraDeTexto(a.Palabras),
		"etiquetas": listaSeguraDeTexto(a.Etiquetas),
		"desde":    a.Desde,
		"hasta":    a.Hasta,
		"dias":     a.Dias,
		"accion":   a.Accion,
		"valor":    a.Valor,
		"veces":    a.Veces,
		"creado":   a.Creado.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if a.UltimaVez != nil {
		vista["ultimaVez"] = a.UltimaVez.UTC().Format("2006-01-02T15:04:05Z")
	}
	return vista
}

func (c *ControladorAutomatizaciones) Listar(w http.ResponseWriter, r *http.Request) {
	if c.Automatizaciones == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin automatizaciones")
		return
	}
	lista, err := c.Automatizaciones.Listar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	vistas := make([]map[string]any, 0, len(lista))
	for _, a := range lista {
		vistas = append(vistas, vistaAutomatizacion(a))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"automatizaciones": vistas})
}

func (c *ControladorAutomatizaciones) Acciones(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK,
		map[string]any{"acciones": servicios.AccionesDeAutomatizacion})
}

func (c *ControladorAutomatizaciones) Crear(w http.ResponseWriter, r *http.Request) {
	if c.Automatizaciones == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin automatizaciones")
		return
	}
	var entrada struct {
		Nombre    string `json:"nombre"`
		Palabras  string `json:"palabras"`
		Etiquetas string `json:"etiquetas"`
		Desde     string `json:"desde"`
		Hasta     string `json:"hasta"`
		Dias      []int  `json:"dias"`
		Accion    string `json:"accion"`
		Valor     string `json:"valor"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	creada, err := c.Automatizaciones.Crear(r.Context(), servicios.NuevaAutomatizacion{
		Nombre: entrada.Nombre, Palabras: entrada.Palabras, Etiquetas: entrada.Etiquetas,
		Desde: entrada.Desde, Hasta: entrada.Hasta, Dias: entrada.Dias,
		Accion: entrada.Accion, Valor: entrada.Valor,
	})
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, vistaAutomatizacion(creada))
}

func (c *ControladorAutomatizaciones) CambiarActivo(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeAutomatizacion(w, r)
	if !ok || c.Automatizaciones == nil {
		return
	}
	var entrada struct {
		Activo    *bool  `json:"activo"`
		Nombre    string `json:"nombre"`
		Palabras  string `json:"palabras"`
		Etiquetas string `json:"etiquetas"`
		Desde     string `json:"desde"`
		Hasta     string `json:"hasta"`
		Dias      []int  `json:"dias"`
		Accion    string `json:"accion"`
		Valor     string `json:"valor"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	// con contenido se edita la regla; sin contenido solo se enciende o apaga.
	if entrada.Nombre != "" || entrada.Palabras != "" || entrada.Etiquetas != "" ||
		entrada.Desde != "" || entrada.Hasta != "" || len(entrada.Dias) > 0 ||
		entrada.Accion != "" || entrada.Valor != "" {
		editada, err := c.Automatizaciones.Editar(r.Context(), id, servicios.NuevaAutomatizacion{
			Nombre: entrada.Nombre, Palabras: entrada.Palabras, Etiquetas: entrada.Etiquetas,
			Desde: entrada.Desde, Hasta: entrada.Hasta, Dias: entrada.Dias,
			Accion: entrada.Accion, Valor: entrada.Valor,
		})
		if err != nil {
			escribirError(w, http.StatusBadRequest, err.Error())
			return
		}
		escribirJSON(w, http.StatusOK, vistaAutomatizacion(editada))
		return
	}
	if entrada.Activo == nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	if err := c.Automatizaciones.CambiarActivo(r.Context(), id, *entrada.Activo); err != nil {
		escribirError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorAutomatizaciones) Borrar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeAutomatizacion(w, r)
	if !ok || c.Automatizaciones == nil {
		return
	}
	if err := c.Automatizaciones.Borrar(r.Context(), id); err != nil {
		escribirError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func idDeAutomatizacion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return 0, false
	}
	return id, true
}
