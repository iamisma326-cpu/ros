// modelos: la pantalla donde la interfaz elige con qué modelo conversar.
//
// en nod el modelo se elige desde la interfaz y se guardan claves, endpoints y
// sesiones de oauth. ros es un despliegue de un solo dueño: el modelo se
// configura por entorno (LLM_BASE_URL, LLM_MODELO, OPENROUTER_API_KEY) y no se
// puede cambiar desde el navegador. Esta pantalla se sirve de solo lectura:
// dice cuál está en uso y, si alguien intenta cambiarlo, explica dónde se
// cambia en vez de fallar sin motivo.
package controladores

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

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
		"label":    "Configurado en el servidor",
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

// Modelos sirve GET /api/models.
func (c *ControladorInterfaz) Modelos(w http.ResponseWriter, _ *http.Request) {
	conexion, seleccion := c.modeloEnUso()
	escribirJSON(w, http.StatusOK, map[string]any{
		"connections": []any{conexion},
		"selection":   seleccion,
	})
}

// noSeCambiaAqui es la respuesta de todo lo que escribiría el modelo.
func noSeCambiaAqui(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"el modelo se configura en el servidor (LLM_MODELO y la clave del proveedor), "+
			"no desde la interfaz")
}

// RegistrarModelos monta las rutas de la pantalla de modelos. Todas menos la
// lectura dicen que el modelo no se cambia desde aquí.
func (c *ControladorInterfaz) RegistrarModelos(r chi.Router) {
	r.Get("/api/models/selection", c.Modelos)
	r.Put("/api/models/selection", noSeCambiaAqui)
	r.Post("/api/models/selection", noSeCambiaAqui)

	// claves de proveedor y endpoints propios: no hay dónde guardarlos sin
	// volver a cifrar secretos en otra tabla
	r.Post("/api/models/keys", noSeCambiaAqui)
	r.Delete("/api/models/keys", noSeCambiaAqui)
	r.Post("/api/models/endpoints", noSeCambiaAqui)

	// azure no aplica: ros habla con lo que diga LLM_BASE_URL
	r.Get("/api/models/azure", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]any{"models": []any{}})
	})

	// oauth: no hay inicio de sesión con el proveedor
	r.Get("/api/models/oauth", sinOAuth)
	r.Post("/api/models/oauth", sinOAuth)
	r.Post("/api/models/oauth/complete", sinOAuth)
	r.Get("/api/models/oauth/status/{attempt}", sinOAuth)
	r.Delete("/api/models/oauth/{attempt}", sinOAuth)

	// conexiones: solo existe la del entorno, que no se refresca ni se borra
	r.Post("/api/models/connections/{id}/refresh", func(w http.ResponseWriter, _ *http.Request) {
		conexion, _ := c.modeloEnUso()
		escribirJSON(w, http.StatusOK, conexion)
	})
	r.Delete("/api/models/connections/{id}", noSeCambiaAqui)
	r.Get("/api/models/connections", c.Modelos)
}

func sinOAuth(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusConflict,
		"ros no usa oauth con el proveedor: la clave vive en el servidor")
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
