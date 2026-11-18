package controladores

import (
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestEnrutadorCompletoNoRepiteRutas(t *testing.T) {
	r := chi.NewRouter()
	apps := &ControladorApps{}
	apps.Rutas(r)
	interfaz := &ControladorInterfaz{ModoDev: true}
	interfaz.Rutas(r)
	interfaz.RegistrarAjustes(r)
	interfaz.RegistrarModelos(r)
	(&ControladorCanales{}).Rutas(r)
	(&ControladorVoz{}).Rutas(r)
	(&ControladorAdjuntos{}).Rutas(r)
	(&ControladorHabilidades{}).Rutas(r)
}
