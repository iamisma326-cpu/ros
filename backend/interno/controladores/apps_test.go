// los endpoints de apps y, sobre todo, que el callback quede publico sin
// abrir el resto.
package controladores

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// appsDePrueba arma el controlador con boveda y un almacen minimo.
func appsDePrueba(t *testing.T) *ControladorApps {
	t.Helper()
	clave := make([]byte, 32)
	if _, err := rand.Read(clave); err != nil {
		t.Fatal(err)
	}
	bov, err := servicios.NuevaBoveda(base64.StdEncoding.EncodeToString(clave))
	if err != nil {
		t.Fatal(err)
	}
	return &ControladorApps{
		Apps: &servicios.ServicioApps{
			Almacen:     almacenApps{}, // ningun estado guardado
			Boveda:      bov,
			Creds:       credencialesDePrueba{},
			CallbackURL: "https://crm.ejemplo.com/api/apps/callback",
		},
		OwnerID: "dueno",
	}
}

// almacenApps no guarda nada: para los tests de endpoint basta.
//
// implementa AlmacenApps entero pero sin efectos: lo que se prueba aqui es el
// enrutado y el candado, no la persistencia.
type almacenApps struct{}

func (almacenApps) GuardarEnBoveda(context.Context, string, string, []byte) (string, error) {
	return "", nil
}
func (almacenApps) LeerBoveda(context.Context, string) ([]byte, error) {
	return nil, errSinDato
}
func (almacenApps) ActualizarBoveda(context.Context, string, []byte) error { return nil }
func (almacenApps) BorrarBoveda(context.Context, string) error             { return nil }
func (almacenApps) GuardarConexion(_ context.Context, c modelos.Conexion) (modelos.Conexion, error) {
	return c, nil
}
func (almacenApps) ConexionesDe(context.Context, string, string) ([]modelos.Conexion, error) {
	return nil, nil
}
func (almacenApps) ConexionDeUno(context.Context, string, string) (modelos.Conexion, error) {
	return modelos.Conexion{}, errSinDato
}
func (almacenApps) MarcarError(context.Context, string, string) error { return nil }
func (almacenApps) RevocarConexion(context.Context, string, string) (string, error) {
	return "", errSinDato
}
func (almacenApps) GuardarConexionPropia(context.Context, modelos.Conexion) (modelos.Conexion, error) {
	return modelos.Conexion{}, errSinDato
}
func (almacenApps) RevocarConexionPorID(context.Context, string, string) (string, error) {
	return "", errSinDato
}
func (almacenApps) CrearEstado(context.Context, modelos.EstadoOAuth) error { return nil }
func (almacenApps) ConsumirEstado(context.Context, string) (modelos.EstadoOAuth, error) {
	return modelos.EstadoOAuth{}, errSinDato
}
func (almacenApps) GuardarMetadataOAuth(context.Context, string, modelos.MetadataOAuth) error {
	return nil
}
func (almacenApps) MetadataOAuthDe(context.Context, string) (modelos.MetadataOAuth, error) {
	return modelos.MetadataOAuth{}, errSinDato
}
func (almacenApps) GuardarHerramientas(context.Context, string, []modelos.HerramientaDescubierta) error {
	return nil
}
func (almacenApps) HerramientasDe(context.Context, string) ([]modelos.HerramientaDescubierta, error) {
	return nil, nil
}

var errSinDato = errors.New("no hay dato")

// credencialesDePrueba dice que si hay credenciales.
type credencialesDePrueba struct{}

func (credencialesDePrueba) CredencialesDe(string) (servicios.Credenciales, bool) {
	return servicios.Credenciales{ClienteID: "id", ClienteSecreto: "secreto"}, true
}

func enrutadorConApps(t *testing.T) http.Handler {
	t.Helper()
	return NuevoEnrutador(Dependencias{
		Salud: &ControladorSalud{VerificarBase: func() error { return nil }},
		Apps:  appsDePrueba(t),
		Token: tokenDePrueba,
	}, []string{"*"})
}

// TestElCallbackDeAppsEsPublico: el proveedor no manda token.
//
// si quedara dentro del candado, el proveedor recibiria 401 al volver y la
// integracion no se completaria nunca. lo que lo protege es el state.
func TestElCallbackDeAppsEsPublico(t *testing.T) {
	h := enrutadorConApps(t)

	codigo := pedir(h, "/api/apps/callback?code=x&state=inventado", nil)
	if codigo == http.StatusUnauthorized {
		t.Fatal("el callback quedo detras del candado del token")
	}
	// sin state valido tiene que ser 400, no 200
	if codigo != http.StatusBadRequest {
		t.Errorf("un state invalido dio %d, esperaba 400", codigo)
	}
}

// TestListarAppsPideToken: el catalogo no es publico.
func TestListarAppsPideToken(t *testing.T) {
	h := enrutadorConApps(t)

	if codigo := pedir(h, "/api/apps", nil); codigo != http.StatusUnauthorized {
		t.Errorf("/api/apps sin token dio %d, esperaba 401", codigo)
	}
}

// TestConectarSinTokenNoRedirige: nadie conecta una app sin permiso.
func TestConectarSinTokenNoRedirige(t *testing.T) {
	h := enrutadorConApps(t)

	codigo := pedir(h, "/api/apps/gmail/conectar", nil)
	if codigo != http.StatusUnauthorized {
		t.Errorf("conectar sin token dio %d, esperaba 401", codigo)
	}
}

// TestElCallbackConErrorDelProveedorFalla: el proveedor puede decir que no.
func TestElCallbackConErrorDelProveedorFalla(t *testing.T) {
	h := enrutadorConApps(t)

	codigo := pedir(h, "/api/apps/callback?error=access_denied&state=x", nil)
	if codigo != http.StatusBadRequest {
		t.Errorf("un error del proveedor dio %d, esperaba 400", codigo)
	}
}

// TestSinAppsConfiguradasNoRevienta: el controlador nil responde, no panica.
func TestSinAppsConfiguradasNoRevienta(t *testing.T) {
	c := &ControladorApps{}
	grabador := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	c.Listar(grabador, peticion)

	if grabador.Code != http.StatusOK {
		t.Errorf("dio %d, esperaba 200 con lista vacia", grabador.Code)
	}
}

// TestSinClaveLasRutasDicenQueFalta.
//
// un 404 de chi parece "esta version no tiene apps"; un 503 con el motivo dice
// lo unico que hay que hacer. esto es lo que ve el panel en produccion cuando
// falta BOVEDA_CLAVE.
func TestSinClaveLasRutasDicenQueFalta(t *testing.T) {
	h := NuevoEnrutador(Dependencias{
		Salud: &ControladorSalud{VerificarBase: func() error { return nil }},
		// Apps nil: falta la clave
		Token: tokenDePrueba,
	}, []string{"*"})

	// el callback es publico: sin configurar tiene que decirlo, no dar 401
	if codigo := pedir(h, "/api/apps/callback?code=x&state=y", nil); codigo != http.StatusServiceUnavailable {
		t.Errorf("el callback sin configurar dio %d, esperaba 503", codigo)
	}

	// y con token, el catalogo tambien
	cabeceras := map[string]string{"Authorization": "Bearer " + tokenDePrueba}
	if codigo := pedir(h, "/api/apps", cabeceras); codigo != http.StatusServiceUnavailable {
		t.Errorf("/api/apps sin configurar dio %d, esperaba 503", codigo)
	}
}

// TestLasRutasDeAppsExisten: la pantalla llama a estas rutas y una que falte
// devuelve un 404 en texto plano que el panel muestra como "no se pudo".
//
// ya paso con la agenda: las rutas se perdieron y el error parecia de red.
func TestLasRutasDeAppsExisten(t *testing.T) {
	h := enrutadorConApps(t)
	cabeceras := map[string]string{"Authorization": "Bearer " + tokenDePrueba}

	pedirCon := func(metodo, ruta, cuerpo string) int {
		peticion := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
		for clave, valor := range cabeceras {
			peticion.Header.Set(clave, valor)
		}
		if cuerpo != "" {
			peticion.Header.Set("Content-Type", "application/json")
		}
		grabador := httptest.NewRecorder()
		h.ServeHTTP(grabador, peticion)
		return grabador.Code
	}

	rutas := []struct{ metodo, ruta, cuerpo string }{
		{http.MethodGet, "/api/apps", ""},
		{http.MethodGet, "/api/apps/catalog", ""},
		{http.MethodPost, "/api/apps/mcp", `{"name":"x","endpoint":"https://127.0.0.1/mcp","auth":"bearer","token":"t"}`},
		{http.MethodPost, "/api/apps/composio", `{}`},
		{http.MethodPost, "/api/apps/composio/enlazar", `{}`},
		{http.MethodPost, "/api/apps/noexiste/connect", "{}"},
		{http.MethodPost, "/api/apps/gmail/accounts/00000000-0000-0000-0000-000000000000/disconnect", "{}"},
		{http.MethodPost, "/api/apps/gmail/revocar", "{}"},
	}
	for _, ruta := range rutas {
		codigo := pedirCon(ruta.metodo, ruta.ruta, ruta.cuerpo)
		if codigo == http.StatusNotFound || codigo == http.StatusMethodNotAllowed {
			t.Errorf("%s %s dio %d: la ruta no existe", ruta.metodo, ruta.ruta, codigo)
		}
	}
}

// TestElMcpPropioYaNoDiceQueHaceFaltaUnNavegador.
//
// la respuesta anterior era un 501 que culpaba al navegador; conectar un
// servidor por json-rpc no necesita navegador, y ese mensaje mandaba al dueño a
// buscar el problema donde no estaba.
func TestElMcpPropioYaNoDiceQueHaceFaltaUnNavegador(t *testing.T) {
	h := enrutadorConApps(t)
	// 127.0.0.1 lo rechaza el filtro ssrf antes de salir a la red: el test no
	// puede depender de internet ni esperar timeouts
	peticion := httptest.NewRequest(http.MethodPost, "/api/apps/mcp",
		strings.NewReader(`{"name":"x","endpoint":"https://127.0.0.1/mcp","auth":"bearer","token":"t"}`))
	peticion.Header.Set("Authorization", "Bearer "+tokenDePrueba)
	peticion.Header.Set("Content-Type", "application/json")
	grabador := httptest.NewRecorder()
	h.ServeHTTP(grabador, peticion)

	if grabador.Code == http.StatusNotImplemented {
		t.Fatalf("sigue respondiendo 501: %s", grabador.Body.String())
	}
	if strings.Contains(grabador.Body.String(), "navegador") {
		t.Fatalf("sigue culpando al navegador: %s", grabador.Body.String())
	}
	if grabador.Code != http.StatusBadRequest {
		t.Fatalf("dio %d: %s", grabador.Code, grabador.Body.String())
	}
}

// TestConectarComposioSinClaveLoDiceAntesDeSalirALaRed: el formulario vacio no
// puede acabar en un timeout de 20 s.
func TestConectarComposioSinClaveLoDiceAntesDeSalirALaRed(t *testing.T) {
	h := enrutadorConApps(t)

	peticion := httptest.NewRequest(http.MethodPost, "/api/apps/composio",
		strings.NewReader(`{"api_key":""}`))
	peticion.Header.Set("Authorization", "Bearer "+tokenDePrueba)
	peticion.Header.Set("Content-Type", "application/json")
	grabador := httptest.NewRecorder()
	h.ServeHTTP(grabador, peticion)

	if grabador.Code != http.StatusBadRequest {
		t.Fatalf("dio %d: %s", grabador.Code, grabador.Body.String())
	}
	if !strings.Contains(grabador.Body.String(), "clave") {
		t.Errorf("no dice qué falta: %s", grabador.Body.String())
	}
}

// TestElCatalogoTieneElMismoContratoQueLaLista: la pantalla pide los dos y
// espera un array de Connection. antes el catalogo era `[]` y la lista de apps
// se pintaba vacia aunque hubiera conexiones.
func TestElCatalogoTieneElMismoContratoQueLaLista(t *testing.T) {
	h := enrutadorConApps(t)
	cabeceras := map[string]string{"Authorization": "Bearer " + tokenDePrueba}

	leer := func(ruta string) []map[string]any {
		peticion := httptest.NewRequest(http.MethodGet, ruta, nil)
		for clave, valor := range cabeceras {
			peticion.Header.Set(clave, valor)
		}
		grabador := httptest.NewRecorder()
		h.ServeHTTP(grabador, peticion)
		if grabador.Code != http.StatusOK {
			t.Fatalf("%s dio %d", ruta, grabador.Code)
		}
		var filas []map[string]any
		if err := json.Unmarshal(grabador.Body.Bytes(), &filas); err != nil {
			t.Fatalf("%s no devolvio un array: %v", ruta, err)
		}
		return filas
	}

	catalogo := leer("/api/apps/catalog")
	if len(catalogo) == 0 {
		t.Fatal("el catalogo vino vacio: la pantalla no tiene nada que pintar")
	}
	for _, fila := range catalogo {
		for _, campo := range []string{"slug", "name", "status", "triggersEnabled"} {
			if _, ok := fila[campo]; !ok {
				t.Fatalf("al catalogo le falta %q en %+v", campo, fila)
			}
		}
	}
}

// TestLaFilaDeUnaAppDeComposioLoDice.
//
// en el panel salía como «servidor mcp», que es falso: va por la API de
// composio. el dueño tiene que poder distinguir de dónde viene cada app.
func TestLaFilaDeUnaAppDeComposioLoDice(t *testing.T) {
	fila := filaDeApp(servicios.EstadoDeApp{
		App:       servicios.App{Slug: "composio-gmail", Nombre: "Gmail"},
		Conectada: true,
	})
	if fila["description"] != "catálogo de composio" {
		t.Errorf("la descripción es %v", fila["description"])
	}
}
