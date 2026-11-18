package controladores

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

const maximoCuerpoDeModelo = 8 << 10

func (c *ControladorInterfaz) modeloEnUso() (conexion map[string]any, seleccion map[string]any) {
	proveedor := c.Proveedor
	if proveedor == "" {
		proveedor = "compatible"
	}
	modelo := c.Modelo
	if modelo == "" {
		modelo = "(sin modelo)"
	}
	conexion = map[string]any{
		"id":       "entorno",
		"provider": proveedor,
		"method":   "api_key",
		"label":    "Configurado en Rous ✨",
		"status":   "connected",
		"managed":  true,
		"models": []any{map[string]any{
			"id":            modelo,
			"name":          modelo,
			"efforts":       []any{},
			"images":        false,
			"contextWindow": 0,
			"pricing":       "variable",
		}},
	}
	seleccion = map[string]any{
		"connectionId": "entorno",
		"modelId":      modelo,
		"effort":       "off",
	}
	return conexion, seleccion
}

func noSeCambiaAqui(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"el modelo se configura en Rous ✨ (LLM_MODELO y la clave del proveedor), "+
			"no desde la interfaz")
}

func (c *ControladorInterfaz) Modelos(w http.ResponseWriter, r *http.Request) {
	if c.ModelosSvc == nil {
		conexion, seleccion := c.modeloEnUso()
		escribirJSON(w, http.StatusOK, map[string]any{
			"connections": []any{conexion},
			"selection":   seleccion,
		})
		return
	}
	c.listaDeModelos(w, r)
}

func (c *ControladorInterfaz) listaDeModelos(w http.ResponseWriter, r *http.Request) {
	conexiones, seleccion, err := c.ModelosSvc.Listar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer tus modelos: "+err.Error())
		return
	}
	if conexiones == nil {
		conexiones = []map[string]any{}
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"connections": conexiones,
		"selection":   seleccion,
		"providers":   servicios.ProveedoresSoportados(),
	})
}

func (c *ControladorInterfaz) conectarClave(w http.ResponseWriter, r *http.Request) {
	var peticion servicios.PeticionDeClave
	if !leerCuerpoDeModelo(w, r, &peticion) {
		return
	}
	c.guardarYResponder(w, r, peticion)
}

func (c *ControladorInterfaz) conectarEndpoint(w http.ResponseWriter, r *http.Request) {
	var peticion servicios.PeticionDeClave
	if !leerCuerpoDeModelo(w, r, &peticion) {
		return
	}
	peticion.Provider = servicios.ProveedorCompatible
	c.guardarYResponder(w, r, peticion)
}

func (c *ControladorInterfaz) guardarYResponder(w http.ResponseWriter, r *http.Request,
	peticion servicios.PeticionDeClave) {

	if err := c.ModelosSvc.Conectar(r.Context(), peticion); err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.listaDeModelos(w, r)
}

func (c *ControladorInterfaz) elegirModelo(w http.ResponseWriter, r *http.Request) {
	var peticion struct {
		ConexionID string `json:"connectionId"`
		ModeloID   string `json:"modelId"`
		Esfuerzo   string `json:"effort"`
	}
	if !leerCuerpoDeModelo(w, r, &peticion) {
		return
	}
	err := c.ModelosSvc.Seleccionar(r.Context(), modelos.SeleccionDeModelo{
		ConexionID: peticion.ConexionID,
		ModeloID:   peticion.ModeloID,
		Esfuerzo:   peticion.Esfuerzo,
	})
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.listaDeModelos(w, r)
}

func (c *ControladorInterfaz) recargarModelos(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "entorno" {
		c.listaDeModelos(w, r)
		return
	}
	if err := c.ModelosSvc.Refrescar(r.Context(), id); err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.listaDeModelos(w, r)
}

func (c *ControladorInterfaz) borrarModelo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "entorno" {
		escribirError(w, http.StatusBadRequest,
			"el modelo del entorno se quita en Rous ✨, no desde la interfaz")
		return
	}
	if err := c.ModelosSvc.Desconectar(r.Context(), id); err != nil {
		if errors.Is(err, repositorios.ErrIDNoValido) {
			escribirError(w, http.StatusBadRequest, err.Error())
			return
		}
		escribirError(w, http.StatusInternalServerError, "no pude desconectar ese proveedor: "+err.Error())
		return
	}
	c.listaDeModelos(w, r)
}

func (c *ControladorInterfaz) proveedoresDeModelo(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"providers": servicios.ProveedoresSoportados(),
	})
}

func leerCuerpoDeModelo(w http.ResponseWriter, r *http.Request, destino any) bool {
	cuerpo, err := io.ReadAll(io.LimitReader(r.Body, maximoCuerpoDeModelo))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer la petición")
		return false
	}
	if len(strings.TrimSpace(string(cuerpo))) == 0 {
		escribirError(w, http.StatusBadRequest, "la petición va vacía")
		return false
	}
	if err := json.Unmarshal(cuerpo, destino); err != nil {
		escribirError(w, http.StatusBadRequest, "la petición no es json válido")
		return false
	}
	return true
}

func (c *ControladorInterfaz) RegistrarModelos(r chi.Router) {
	r.Get("/api/models/selection", c.Modelos)
	r.Get("/api/models/providers", c.proveedoresDeModelo)

	if c.ModelosSvc == nil {
		r.Put("/api/models/selection", noSeCambiaAqui)
		r.Post("/api/models/selection", noSeCambiaAqui)
		r.Post("/api/models/keys", noSeCambiaAqui)
		r.Delete("/api/models/keys", noSeCambiaAqui)
		r.Post("/api/models/endpoints", noSeCambiaAqui)
		r.Delete("/api/models/connections/{id}", noSeCambiaAqui)
	} else {
		r.Put("/api/models/selection", c.elegirModelo)
		r.Post("/api/models/selection", c.elegirModelo)
		r.Post("/api/models/keys", c.conectarClave)
		r.Post("/api/models/endpoints", c.conectarEndpoint)
		r.Delete("/api/models/connections/{id}", c.borrarModelo)
	}

	r.Get("/api/models/azure", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]any{"models": []any{}})
	})

	r.Get("/api/models/oauth", sinOAuth)
	r.Post("/api/models/oauth", sinOAuth)
	r.Post("/api/models/oauth/complete", sinOAuth)
	r.Get("/api/models/oauth/status/{attempt}", sinOAuth)
	r.Delete("/api/models/oauth/{attempt}", sinOAuth)

	r.Post("/api/models/connections/{id}/refresh", c.recargarModelosUnico)
	r.Get("/api/models/connections", c.Modelos)
}

func (c *ControladorInterfaz) recargarModelosUnico(w http.ResponseWriter, r *http.Request) {
	if c.ModelosSvc == nil {
		conexion, _ := c.modeloEnUso()
		escribirJSON(w, http.StatusOK, conexion)
		return
	}
	c.recargarModelos(w, r)
}

func sinOAuth(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"Rous ✨ no entra con tu cuenta a ningún proveedor: se usa una clave de API")
}

func descripcionDelModelo(proveedor, modelo string) string {
	if modelo == "" {
		return proveedor
	}
	if strings.EqualFold(proveedor, "personalizado") {
		return modelo
	}
	return proveedor + " · " + modelo
}
