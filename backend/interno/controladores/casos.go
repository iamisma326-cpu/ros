package controladores

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Los casos: lo que la IA dejó a una persona.

type ControladorCasos struct {
	Casos *servicios.ServicioCasos
}

func (c *ControladorCasos) Rutas(r chi.Router) {
	r.Get("/api/casos", c.Listar)
	r.Get("/api/casos/resumen", c.Resumen)
	r.Get("/api/casos/{id}", c.Detalle)
	r.Post("/api/casos/{id}/tomar", c.Tomar)
	r.Post("/api/casos/{id}/responder", c.Responder)
	r.Post("/api/casos/{id}/resolver", c.Resolver)
}

func (c *ControladorCasos) listo(w http.ResponseWriter) bool {
	if c.Casos == nil {
		escribirError(w, http.StatusServiceUnavailable, "los casos no están configurados")
		return false
	}
	return true
}

func idDeCaso(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "caso invalido")
		return 0, false
	}
	return id, true
}

func (c *ControladorCasos) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	limite := 50
	if l, err := strconv.Atoi(r.URL.Query().Get("limite")); err == nil && l > 0 && l <= 200 {
		limite = l
	}
	lista, err := c.Casos.Listar(r.Context(), r.URL.Query().Get("estado"), limite)
	if err != nil {
		responderErrorCasos(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(lista))
	for _, caso := range lista {
		salida = append(salida, vistaCaso(caso))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"casos": salida})
}

func (c *ControladorCasos) Resumen(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	contadores, err := c.Casos.Contar(r.Context())
	if err != nil {
		responderErrorCasos(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"porEstado": contadores})
}

func (c *ControladorCasos) Detalle(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCaso(w, r)
	if !ok {
		return
	}
	caso, mensajes, err := c.Casos.Detalle(r.Context(), id)
	if err != nil {
		responderErrorCasos(w, err)
		return
	}
	hilo := make([]map[string]any, 0, len(mensajes))
	for _, m := range mensajes {
		hilo = append(hilo, map[string]any{
			"id": m.ID, "autor": m.Autor, "texto": m.Texto, "creado": m.Creado,
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"caso":     vistaCaso(caso),
		"mensajes": hilo,
	})
}

func (c *ControladorCasos) Tomar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCaso(w, r)
	if !ok {
		return
	}
	caso, err := c.Casos.Tomar(r.Context(), id)
	if err != nil {
		responderErrorCasos(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaCaso(caso))
}

func (c *ControladorCasos) Responder(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCaso(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Texto string `json:"texto"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	caso, err := c.Casos.Responder(r.Context(), id, entrada.Texto)
	if err != nil {
		responderErrorCasos(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaCaso(caso))
}

func (c *ControladorCasos) Resolver(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCaso(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Resolucion  string `json:"resolucion"`
		ReactivarIA bool   `json:"reactivarIa"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	caso, err := c.Casos.Resolver(r.Context(), id, entrada.Resolucion, entrada.ReactivarIA)
	if err != nil {
		responderErrorCasos(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaCaso(caso))
}

func vistaCaso(c modelos.Caso) map[string]any {
	return map[string]any{
		"id":           c.ID,
		"chatJid":      c.ChatJID,
		"agenteId":     c.AgenteID,
		"agenteNombre": c.AgenteNombre,
		"motivo":       c.Motivo,
		"estado":       c.Estado,
		"resumen":      c.Resumen,
		"resolucion":   c.Resolucion,
		"contacto":     c.NombreContacto,
		"ultimoTexto":  c.UltimoTexto,
		"mensajes":     c.Mensajes,
		"creado":       c.Creado,
		"actualizado":  c.Actualizado,
		"resueltoEn":   c.ResueltoEn,
	}
}

func responderErrorCasos(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrCasoYaResuelto):
		escribirError(w, http.StatusConflict, "el caso ya está resuelto")
	case errors.Is(err, servicios.ErrTextoVacio):
		escribirError(w, http.StatusBadRequest, "escribe algo antes de enviar")
	case errors.Is(err, repositorios.ErrCasoNoExiste):
		escribirError(w, http.StatusNotFound, "ese caso no existe")
	default:
		escribirError(w, http.StatusInternalServerError, "no pude completar la operación: "+err.Error())
	}
}
