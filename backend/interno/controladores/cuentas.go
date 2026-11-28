package controladores

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las cuentas de canal: por dónde entra y sale cada conversación.
//
// Aquí solo se consulta. El dueño no da de alta cuentas ni borra números: la
// cuenta de canal (WhatsApp, Telegram, web) se registra sola en cuanto entra
// el primer mensaje. Para una pyme el número es uno, y una pantalla para
// llevar la cuenta de varios números es ruido.

type ControladorCuentas struct {
	Cuentas *servicios.ServicioCuentas
}

func (c *ControladorCuentas) Rutas(r chi.Router) {
	r.Get("/api/cuentas", c.Listar)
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
