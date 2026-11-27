package controladores

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las cuentas de canal: por dónde entra y sale cada conversación.

type ControladorCuentas struct {
	Cuentas *servicios.ServicioCuentas
}

func (c *ControladorCuentas) Rutas(r chi.Router) {
	r.Get("/api/cuentas", c.Listar)
	r.Post("/api/cuentas", c.Crear)
	r.Delete("/api/cuentas/{id}", c.Borrar)
	r.Get("/api/cuentas/proveedores", c.Proveedores)
}

func vistaCuenta(c repositorios.CuentaDeCanal) map[string]any {
	return map[string]any{
		"id":             c.ID,
		"proveedor":      c.Proveedor,
		"nombre":         c.Nombre,
		"telefono":       c.Telefono,
		"identificador":  c.Identificador,
		"estado":         c.Estado,
		"conversaciones": c.Conversaciones,
		"creado":         c.Creado.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func (c *ControladorCuentas) Proveedores(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"proveedores": servicios.ProveedoresDeCuenta})
}

func (c *ControladorCuentas) Listar(w http.ResponseWriter, r *http.Request) {
	if c.Cuentas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin cuentas")
		return
	}
	lista, err := c.Cuentas.Listar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	vistas := make([]map[string]any, 0, len(lista))
	for _, cuenta := range lista {
		vistas = append(vistas, vistaCuenta(cuenta))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"cuentas": vistas})
}

func (c *ControladorCuentas) Crear(w http.ResponseWriter, r *http.Request) {
	if c.Cuentas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin cuentas")
		return
	}
	var entrada struct {
		Proveedor     string `json:"proveedor"`
		Nombre        string `json:"nombre"`
		Telefono      string `json:"telefono"`
		Identificador string `json:"identificador"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	creada, err := c.Cuentas.Crear(r.Context(), entrada.Proveedor, entrada.Nombre,
		entrada.Telefono, entrada.Identificador)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, vistaCuenta(creada))
}

func (c *ControladorCuentas) Borrar(w http.ResponseWriter, r *http.Request) {
	if c.Cuentas == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin cuentas")
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return
	}
	if err := c.Cuentas.Borrar(r.Context(), id); err != nil {
		escribirError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
