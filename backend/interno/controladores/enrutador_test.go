package controladores

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const tokenDePrueba = "token-de-prueba"

func enrutadorDePrueba() http.Handler {
	salud := &ControladorSalud{
		VerificarBase: func() error { return nil },
	}
	return NuevoEnrutador(Dependencias{
		Salud: salud,
		Token: tokenDePrueba,
	}, []string{"*"})
}

func pedir(h http.Handler, ruta string, cabeceras map[string]string) int {
	peticion := httptest.NewRequest(http.MethodGet, ruta, nil)
	for clave, valor := range cabeceras {
		peticion.Header.Set(clave, valor)
	}
	grabador := httptest.NewRecorder()
	h.ServeHTTP(grabador, peticion)
	return grabador.Code
}

func TestSaludSinToken(t *testing.T) {
	if codigo := pedir(enrutadorDePrueba(), "/api/salud", nil); codigo != http.StatusOK {
		t.Fatalf("/api/salud sin token dio %d, queria 200", codigo)
	}
}

func TestEstadoExigeToken(t *testing.T) {
	casos := []struct {
		nombre    string
		cabeceras map[string]string
		esperado  int
	}{
		{"sin token", nil, http.StatusUnauthorized},
		{"token equivocado", map[string]string{"Authorization": "Bearer no-es"}, http.StatusUnauthorized},
		{"token correcto", map[string]string{"Authorization": "Bearer " + tokenDePrueba}, http.StatusOK},
		{"por X-Token", map[string]string{"X-Token": tokenDePrueba}, http.StatusOK},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			codigo := pedir(enrutadorDePrueba(), "/api/estado", caso.cabeceras)
			if codigo != caso.esperado {
				t.Fatalf("dio %d, queria %d", codigo, caso.esperado)
			}
		})
	}
}
