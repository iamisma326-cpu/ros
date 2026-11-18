package controladores

import (
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestLaBovedaYaNoEstaEnElEnrutador(t *testing.T) {
	r := chi.NewRouter()
	interfaz := &ControladorInterfaz{}
	interfaz.Rutas(r)
	interfaz.RegistrarAjustes(r)
	interfaz.RegistrarModelos(r)
	(&ControladorMenores{}).Rutas(r)

	var recorrer func(chi.Routes)
	recorrer = func(rutas chi.Routes) {
		for _, ruta := range rutas.Routes() {
			if strings.HasPrefix(ruta.Pattern, "/api/vault") {
				t.Errorf("sigue registrada la ruta %q", ruta.Pattern)
			}
			if sub, ok := ruta.SubRoutes.(chi.Routes); ok {
				recorrer(sub)
			}
		}
	}
	recorrer(r)
}
