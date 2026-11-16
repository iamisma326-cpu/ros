// los endpoints de apps y, sobre todo, que el callback quede publico sin
// abrir el resto.
package controladores

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/servicios"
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
