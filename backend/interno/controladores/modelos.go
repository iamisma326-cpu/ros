// modelos: la pantalla donde se elige con qué modelo conversar.
//
// hay dos caminos y conviven a proposito:
//   - con `ServicioModelos` montado, el dueño pega su clave y elige el modelo
//     desde el navegador. es el caso normal.
//   - sin el, la pantalla sigue diciendo la verdad: el modelo viene del
//     entorno y no se cambia aqui. asi una instalacion sin base de datos o sin
//     BOVEDA_CLAVE no miente.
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

// maximoCuerpoDeModelo acota lo que se acepta al guardar una clave.
const maximoCuerpoDeModelo = 8 << 10

// modeloEnUso arma la única conexión que existe: la del entorno.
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

// noSeCambiaAqui es la respuesta de todo lo que escribiría el modelo cuando no
// hay servicio de modelos montado.
func noSeCambiaAqui(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"el modelo se configura en Rous ✨ (LLM_MODELO y la clave del proveedor), "+
			"no desde la interfaz")
}

// Modelos sirve GET /api/models.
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

// listaDeModelos responde con el estado completo, que es lo que espera la
// pantalla despues de cada cambio.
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

// conectarClave sirve POST /api/models/keys.
func (c *ControladorInterfaz) conectarClave(w http.ResponseWriter, r *http.Request) {
	var peticion servicios.PeticionDeClave
	if !leerCuerpoDeModelo(w, r, &peticion) {
		return
	}
	c.guardarYResponder(w, r, peticion)
}

// conectarEndpoint sirve POST /api/models/endpoints: una url propia.
func (c *ControladorInterfaz) conectarEndpoint(w http.ResponseWriter, r *http.Request) {
	var peticion servicios.PeticionDeClave
	if !leerCuerpoDeModelo(w, r, &peticion) {
		return
	}
	peticion.Provider = servicios.ProveedorCompatible
	c.guardarYResponder(w, r, peticion)
}

// guardarYResponder valida la clave y devuelve el estado nuevo.
func (c *ControladorInterfaz) guardarYResponder(w http.ResponseWriter, r *http.Request,
	peticion servicios.PeticionDeClave) {

	if err := c.ModelosSvc.Conectar(r.Context(), peticion); err != nil {
		// 400, no 500: la clave la puso una persona y el motivo es suyo
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.listaDeModelos(w, r)
}

// elegirModelo sirve PUT /api/models/selection.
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

// recargarModelos sirve POST /api/models/connections/{id}/refresh.
func (c *ControladorInterfaz) recargarModelos(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "entorno" {
		// el del entorno no tiene proveedor al que preguntar
		c.listaDeModelos(w, r)
		return
	}
	if err := c.ModelosSvc.Refrescar(r.Context(), id); err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.listaDeModelos(w, r)
}

// borrarModelo sirve DELETE /api/models/connections/{id}.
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

// provinciasDeModelo sirve GET /api/models/providers: lo que la rejilla puede
// pintar. sin esto la interfaz ofrece cuarenta proveedores y solo funcionan
// unos pocos, que es peor que ofrecer los que funcionan.
func (c *ControladorInterfaz) proveedoresDeModelo(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"providers": servicios.ProveedoresSoportados(),
	})
}

// leerCuerpoDeModelo lee y valida el json de la peticion.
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

// RegistrarModelos monta las rutas de la pantalla de modelos.
func (c *ControladorInterfaz) RegistrarModelos(r chi.Router) {
	r.Get("/api/models/selection", c.Modelos)
	r.Get("/api/models/providers", c.proveedoresDeModelo)

	if c.ModelosSvc == nil {
		// sin servicio no hay donde guardar nada: se dice, no se finge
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

	// azure no aplica: ros habla con lo que diga la conexion elegida
	r.Get("/api/models/azure", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]any{"models": []any{}})
	})

	// oauth: no hay inicio de sesión con el proveedor
	r.Get("/api/models/oauth", sinOAuth)
	r.Post("/api/models/oauth", sinOAuth)
	r.Post("/api/models/oauth/complete", sinOAuth)
	r.Get("/api/models/oauth/status/{attempt}", sinOAuth)
	r.Delete("/api/models/oauth/{attempt}", sinOAuth)

	// conexiones: recargar el catalogo y leer la lista
	r.Post("/api/models/connections/{id}/refresh", c.recargarModelosUnico)
	r.Get("/api/models/connections", c.Modelos)
}

// recargarModelosUnico elige entre el camino real y el de solo lectura.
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

// descripcionDelModelo es lo que el aviso del chat muestra: proveedor y modelo
// en una línea, sin inventar una casa comercial que no existe.
func descripcionDelModelo(proveedor, modelo string) string {
	if modelo == "" {
		return proveedor
	}
	if strings.EqualFold(proveedor, "personalizado") {
		return modelo
	}
	return proveedor + " · " + modelo
}
