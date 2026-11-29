package controladores

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ros/backend/interno/servicios"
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
	}, []string{"*"})

	rutas := []string{
		"/api/plantillas",
		"/api/horario",
		"/api/analitica",
		"/api/webhooks",
		"/api/webhooks/eventos",
		"/api/automatizaciones",
		"/api/automatizaciones/acciones",
	}
	for _, ruta := range rutas {
		codigo := pedir(enrutador, ruta, map[string]string{"Authorization": "Bearer " + tokenDePrueba})
		if codigo == http.StatusNotFound {
			t.Errorf("%s devuelve 404: el controlador no está registrado", ruta)
		}
	}
}


// Lo mismo para los agentes: si el controlador deja de registrarse, sus
// pantallas contestan 404 en producción sin que nada se queje.
func TestLosAgentesRegistranSusRutas(t *testing.T) {
	enrutador := NuevoEnrutador(Dependencias{
		Salud:   &ControladorSalud{VerificarBase: func() error { return nil }},
		Token:   tokenDePrueba,
		Agentes: &ControladorAgentes{Agentes: &servicios.ServicioAgentes{}},
	}, []string{"*"})

	cabeceras := map[string]string{"Authorization": "Bearer " + tokenDePrueba}
	for _, ruta := range []string{"/api/agentes", "/api/agentes/1"} {
		if codigo := pedir(enrutador, ruta, cabeceras); codigo == http.StatusNotFound {
			t.Errorf("%s devuelve 404: el controlador no está registrado", ruta)
		}
	}

	peticion := httptest.NewRequest(http.MethodPost, "/api/agentes/1/eliminar", strings.NewReader("{}"))
	peticion.Header.Set("Authorization", "Bearer "+tokenDePrueba)
	grabador := httptest.NewRecorder()
	enrutador.ServeHTTP(grabador, peticion)
	if grabador.Code == http.StatusNotFound {
		t.Error("/api/agentes/1/eliminar devuelve 404: la ruta no está registrada")
	}
}

// La sugerencia de huecos de una plantilla: ruta nueva en la bandeja.
func TestLaSugerenciaDePlantillaEstaRegistrada(t *testing.T) {
	enrutador := NuevoEnrutador(Dependencias{
		Salud:      &ControladorSalud{VerificarBase: func() error { return nil }},
		Token:      tokenDePrueba,
		Plantillas: &ControladorPlantillas{Plantillas: &servicios.ServicioPlantillas{}},
	}, []string{"*"})

	peticion := httptest.NewRequest(http.MethodPost, "/api/bandeja/51999998877@s.whatsapp.net/plantilla/sugerencia", strings.NewReader(`{"plantillaId":1}`))
	peticion.Header.Set("Authorization", "Bearer "+tokenDePrueba)
	grabador := httptest.NewRecorder()
	enrutador.ServeHTTP(grabador, peticion)
	if grabador.Code == http.StatusNotFound {
		t.Error("/api/bandeja/{jid}/plantilla/sugerencia devuelve 404: la ruta no está registrada")
	}
}

// La subida de PDFs desde la computadora: ruta nueva en el conocimiento.
func TestLaSubidaDeArchivoEstaRegistrada(t *testing.T) {
	enrutador := NuevoEnrutador(Dependencias{
		Salud:        &ControladorSalud{VerificarBase: func() error { return nil }},
		Token:        tokenDePrueba,
		Conocimiento: &ControladorConocimiento{},
	}, []string{"*"})

	peticion := httptest.NewRequest(http.MethodPost, "/api/conocimiento/archivo", strings.NewReader("x"))
	peticion.Header.Set("Authorization", "Bearer "+tokenDePrueba)
	grabador := httptest.NewRecorder()
	enrutador.ServeHTTP(grabador, peticion)
	if grabador.Code == http.StatusNotFound {
		t.Error("/api/conocimiento/archivo devuelve 404: la ruta no está registrada")
	}
}

// La subida de PDFs desde la computadora: ruta nueva en el conocimiento.
func TestLaSubidaDeArchivoEstaRegistrada(t *testing.T) {
	enrutador := NuevoEnrutador(Dependencias{
		Salud:        &ControladorSalud{VerificarBase: func() error { return nil }},
		Token:        tokenDePrueba,
		Conocimiento: &ControladorConocimiento{},
	}, []string{"*"})

	peticion := httptest.NewRequest(http.MethodPost, "/api/conocimiento/archivo", strings.NewReader("x"))
	peticion.Header.Set("Authorization", "Bearer "+tokenDePrueba)
	grabador := httptest.NewRecorder()
	enrutador.ServeHTTP(grabador, peticion)
	if grabador.Code == http.StatusNotFound {
		t.Error("/api/conocimiento/archivo devuelve 404: la ruta no está registrada")
	}
}
