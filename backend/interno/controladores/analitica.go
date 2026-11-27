package controladores

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

// La analítica: una sola llamada para el panel.

type ControladorAnalitica struct {
	Repo    *repositorios.RepoAnalitica
	OwnerID string
	Zona    string
}

func (c *ControladorAnalitica) Rutas(r chi.Router) {
	r.Get("/api/analitica", c.Resumen)
}

func (c *ControladorAnalitica) Resumen(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin analitica")
		return
	}
	dueno := c.OwnerID
	if dueno == "" {
		dueno = "dueno"
	}
	dias, err := strconv.Atoi(r.URL.Query().Get("dias"))
	if err != nil {
		dias = 14
	}
	resumen, err := c.Repo.Resumen(r.Context(), dueno, c.Zona, dias)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, resumen)
}
