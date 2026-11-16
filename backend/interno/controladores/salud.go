// salud: dos endpoints distintos a proposito.
//
// /api/salud NO toca la base. Railway lo llama cada pocos minutos y si
// consultara Postgres mantendria despierto el compute de Neon, que en el plan
// gratuito solo da 100 CU-horas al mes.
package controladores

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

type ControladorSalud struct {
	// VerificarBase existe pero no se usa en /api/salud; se expone aparte
	VerificarBase func() error
}

func (c *ControladorSalud) Rutas(r chi.Router) {
	// solo /api/salud va aqui: railway lo llama sin token y no puede llevarlo.
	// /api/estado toca postgres, asi que vive en el grupo con candado (RutasProtegidas).
	r.Get("/api/salud", c.Vivo)
}

// RutasProtegidas registra lo que consulta la base. Se monta dentro del grupo
// con token: un /api/estado abierto deja que cualquiera despierte Neon y gaste
// las 100 CU-horas del mes (§17).
func (c *ControladorSalud) RutasProtegidas(r chi.Router) {
	r.Get("/api/estado", c.EstadoReal)
}

// Vivo responde sin consultar nada. Es lo que usa el healthcheck.
func (c *ControladorSalud) Vivo(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]string{"estado": "vivo"})
}

// EstadoReal si consulta la base: lo usa el frontend para saber si todo va.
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
