package controladores

import (
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// La bóveda de contraseñas y tarjetas se fue entera (0023): ni pantalla, ni
// endpoints, ni tablas. El agente no tenía herramienta que la leyera, no hay
// navegador que rellene formularios y no hay cobros, así que guardar secretos
// del dueño era superficie de ataque a cambio de nada.
//
// Esta prueba existe para que no vuelva sola: si alguien reintroduce una ruta
// `/api/vault`, falla aquí y no en producción.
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
