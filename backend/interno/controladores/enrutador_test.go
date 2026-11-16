// el candado del enrutador. antes de esto /api/estado quedaba publico porque
// el controlador de salud registraba las dos rutas juntas y el enrutador
// montaba ese controlador fuera del grupo con token.
package controladores

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const tokenDePrueba = "token-de-prueba"

// arma el enrutador completo con dobles de los controladores que importan.
// los que no hacen falta aqui se dejan en nil: el enrutador los salta.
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

// /api/salud es lo unico que puede quedar abierto: railway lo llama sin token
// y si devuelve 401 el deploy entra en bucle aunque el servidor este bien.
func TestSaludSinToken(t *testing.T) {
	if codigo := pedir(enrutadorDePrueba(), "/api/salud", nil); codigo != http.StatusOK {
		t.Fatalf("/api/salud sin token dio %d, queria 200", codigo)
	}
}

// /api/estado consulta postgres. abierto dejaria que cualquiera despierte a
// Neon y gastara las 100 CU-horas del mes.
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
