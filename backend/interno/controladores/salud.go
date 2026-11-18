package controladores

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

type ControladorSalud struct {
	VerificarBase func() error
}

func (c *ControladorSalud) Rutas(r chi.Router) {
	r.Get("/api/salud", c.Vivo)
}

func (c *ControladorSalud) RutasProtegidas(r chi.Router) {
	r.Get("/api/estado", c.EstadoReal)
}

func (c *ControladorSalud) Vivo(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]string{"estado": "vivo"})
}

func (c *ControladorSalud) EstadoReal(w http.ResponseWriter, _ *http.Request) {
	base := "ok"
	if c.VerificarBase != nil {
		if err := c.VerificarBase(); err != nil {
			base = "error: " + err.Error()
		}
	}
	codigo := http.StatusOK
	if base != "ok" {
		codigo = http.StatusServiceUnavailable
	}
	escribirJSON(w, codigo, map[string]string{"estado": "vivo", "base": base})
}
