// la puerta de produccion: sin /api/access la interfaz se queda para siempre
// en "unauthorized" porque /api/dev/entrar esta apagado fuera de desarrollo.
package controladores

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func enrutadorDeAcceso(modoDev bool) http.Handler {
	r := chi.NewRouter()
	iface := &ControladorInterfaz{Token: tokenDePrueba, ModoDev: modoDev}
	iface.RutasPublicas(r)
	r.Group(func(protegidas chi.Router) {
		protegidas.Use(Autorizador(tokenDePrueba))
		protegidas.Get("/api/session", iface.Sesion)
	})
	return r
}

func postAcceso(h http.Handler, cuerpo string) *httptest.ResponseRecorder {
	peticion := httptest.NewRequest(http.MethodPost, "/api/access", strings.NewReader(cuerpo))
	peticion.Header.Set("Content-Type", "application/json")
	grabador := httptest.NewRecorder()
	h.ServeHTTP(grabador, peticion)
	return grabador
}

func TestAccesoConElTokenCorrectoDejaLaCookie(t *testing.T) {
	grabador := postAcceso(enrutadorDeAcceso(false), `{"key":"token-de-prueba"}`)
	if grabador.Code != http.StatusOK {
		t.Fatalf("dio %d, queria 200", grabador.Code)
	}
	cookie := grabador.Result().Cookies()
	if len(cookie) != 1 {
		t.Fatalf("esperaba una cookie, hay %d", len(cookie))
	}
	if cookie[0].Name != "ros_token" || cookie[0].Value != tokenDePrueba {
		t.Fatalf("cookie inesperada: %s=%s", cookie[0].Name, cookie[0].Value)
	}
	if !cookie[0].HttpOnly {
		t.Error("la cookie tiene que ser HttpOnly: el react no debe leer el token")
	}
}

func TestAccesoDetrasDeVercelMarcaSecure(t *testing.T) {
	peticion := httptest.NewRequest(http.MethodPost, "/api/access",
		strings.NewReader(`{"key":"token-de-prueba"}`))
	peticion.Header.Set("X-Forwarded-Proto", "https")
	grabador := httptest.NewRecorder()
	enrutadorDeAcceso(false).ServeHTTP(grabador, peticion)

	cookie := grabador.Result().Cookies()
	if len(cookie) != 1 || !cookie[0].Secure {
		t.Fatalf("esperaba cookie Secure detras de https, obtuve %+v", cookie)
	}
}

func TestAccesoConTokenEquivocadoNoAbreLaPuerta(t *testing.T) {
	for _, cuerpo := range []string{`{"key":"no-es"}`, `{"key":""}`, `{}`} {
		grabador := postAcceso(enrutadorDeAcceso(false), cuerpo)
		if grabador.Code != http.StatusUnauthorized {
			t.Errorf("%s dio %d, queria 401", cuerpo, grabador.Code)
		}
		if len(grabador.Result().Cookies()) != 0 {
			t.Errorf("%s dejo una cookie y no debia", cuerpo)
		}
	}
}

func TestAccesoNoExponeElTokenEnLaRespuesta(t *testing.T) {
	grabador := postAcceso(enrutadorDeAcceso(false), `{"key":"token-de-prueba"}`)
	if strings.Contains(grabador.Body.String(), tokenDePrueba) {
		t.Fatal("la respuesta repite el token: no debe salir del cuerpo")
	}
}

// /api/dev/entrar reparte el token sin pedirlo: solo puede existir en desarrollo
func TestEntradaSinTokenSoloEnModoDev(t *testing.T) {
	produccion := httptest.NewRequest(http.MethodPost, "/api/dev/entrar", nil)
	grabador := httptest.NewRecorder()
	enrutadorDeAcceso(false).ServeHTTP(grabador, produccion)
	if grabador.Code != http.StatusNotFound {
		t.Fatalf("en produccion /api/dev/entrar dio %d, queria 404", grabador.Code)
	}

	desarrollo := httptest.NewRequest(http.MethodPost, "/api/dev/entrar", nil)
	grabador = httptest.NewRecorder()
	enrutadorDeAcceso(true).ServeHTTP(grabador, desarrollo)
	if grabador.Code != http.StatusOK {
		t.Fatalf("en desarrollo /api/dev/entrar dio %d, queria 200", grabador.Code)
	}
}
