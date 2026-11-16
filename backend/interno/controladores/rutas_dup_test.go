package controladores

import (
	"testing"

	"github.com/go-chi/chi/v5"
)

// montar el enrutador completo no debe entrar en panico por rutas repetidas:
// chi hace panic al registrar dos veces el mismo patron, y eso solo se ve al
// arrancar el servidor.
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
	(&ControladorBoveda{}).Rutas(r)
	(&ControladorHabilidades{}).Rutas(r)
}
