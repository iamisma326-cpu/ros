package controladores

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

type ControladorPreferencias struct {
	Repo *repositorios.RepoPreferencias
}

func (c *ControladorPreferencias) Rutas(r chi.Router) {
	r.Get("/api/preferences", c.Leer)
	r.Patch("/api/preferences", c.Guardar)
}

func preferenciasPorDefecto(guardadas map[string]any) map[string]any {
	salida := map[string]any{
		"speechVoice":       nil,
		"speechReply":       "auto",
		"notificationRule":  "",
		"rules":             "",
		"timeZone":          nil,
		"locale":            "es-PE",
		"hourCycle":         "auto",
		"quietHoursEnabled": false,
		"quietStart":        "22:00",
		"quietEnd":          "08:00",
		"proactivePaused":   false,
		"whatsappTransport": nil,
	}
	for k, v := range guardadas {
		salida[k] = v
	}
	return salida
}

func (c *ControladorPreferencias) Leer(w http.ResponseWriter, r *http.Request) {
	guardadas, err := c.Repo.Obtener(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las preferencias: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, preferenciasPorDefecto(guardadas))
}

func (c *ControladorPreferencias) Guardar(w http.ResponseWriter, r *http.Request) {
	var cambio map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&cambio); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	delete(cambio, "id")
	delete(cambio, "actualizado")
	if len(cambio) == 0 {
		c.Leer(w, r)
		return
	}
	guardadas, err := c.Repo.Actualizar(r.Context(), cambio)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar las preferencias: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, preferenciasPorDefecto(guardadas))
}
