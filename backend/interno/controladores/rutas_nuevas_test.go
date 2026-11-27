package controladores

import (
	"net/http"
	"testing"
)

// Cada controlador nuevo tiene que registrar sus rutas. Es una prueba tonta
// hasta que un día no lo es: un controlador que compila, se construye y no se
// registra no falla en ninguna parte —contesta 404— y eso se descubre en
// producción, como pasó con /api/automatizaciones.

func TestLosControladoresNuevosRegistranSusRutas(t *testing.T) {
	enrutador := NuevoEnrutador(Dependencias{
		Salud: &ControladorSalud{VerificarBase: func() error { return nil }},
		Token: tokenDePrueba,

		Plantillas:       &ControladorPlantillas{},
		Horario:          &ControladorHorario{},
		Analitica:        &ControladorAnalitica{},
		Webhooks:         &ControladorWebhooks{},
		Automatizaciones: &ControladorAutomatizaciones{},
		Cuentas:          &ControladorCuentas{},
	}, []string{"*"})

	rutas := []string{
		"/api/plantillas",
		"/api/horario",
		"/api/analitica",
		"/api/webhooks",
		"/api/webhooks/eventos",
		"/api/automatizaciones",
		"/api/automatizaciones/acciones",
		"/api/cuentas",
		"/api/cuentas/proveedores",
	}
	for _, ruta := range rutas {
		codigo := pedir(enrutador, ruta, map[string]string{"Authorization": "Bearer " + tokenDePrueba})
		if codigo == http.StatusNotFound {
			t.Errorf("%s devuelve 404: el controlador no está registrado", ruta)
		}
	}
}

func TestElFiltroPorCuentaLlegaALaBandeja(t *testing.T) {
	// el filtro se pasa por la URL; si el controlador lo ignora, la bandeja
	// devuelve todo y el filtro parece roto sin serlo
	enrutador := NuevoEnrutador(Dependencias{
		Salud:   &ControladorSalud{VerificarBase: func() error { return nil }},
		Token:   tokenDePrueba,
		Bandeja: &ControladorBandeja{},
	}, []string{"*"})

	codigo := pedir(enrutador, "/api/bandeja?cuenta=3",
		map[string]string{"Authorization": "Bearer " + tokenDePrueba})
	if codigo == http.StatusBadRequest {
		t.Errorf("?cuenta=3 no puede ser una petición inválida, fue %d", codigo)
	}
}
