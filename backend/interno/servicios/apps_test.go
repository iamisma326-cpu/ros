package servicios_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// errNoEncontrado es el error del almacen falso.
var errNoEncontrado = errors.New("no encontrado")

// almacenEnMemoria cumple AlmacenApps sin base de datos.
//
// lo que importa aqui es la logica del servicio (state, cifrado, canje); la
// persistencia real se prueba en repositorios/apps_integracion_test.go.
type almacenEnMemoria struct {
	mu         sync.Mutex
	estados    map[string]modelos.EstadoOAuth
	boveda     map[string][]byte
	conexiones []modelos.Conexion
	orden      int
	meta       map[string]modelos.MetadataOAuth
	tools      map[string][]modelos.HerramientaDescubierta
}

func nuevoAlmacen() *almacenEnMemoria {
	return &almacenEnMemoria{
		estados: map[string]modelos.EstadoOAuth{},
		boveda:  map[string][]byte{},
		meta:    map[string]modelos.MetadataOAuth{},
		tools:   map[string][]modelos.HerramientaDescubierta{},
	}
}

func (a *almacenEnMemoria) GuardarEnBoveda(_ context.Context, _ string, _ string, blob []byte) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.orden++
	id := string(rune('a' + a.orden))
	a.boveda[id] = blob
	return id, nil
}

func (a *almacenEnMemoria) LeerBoveda(_ context.Context, id string) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.boveda[id]
	if !ok {
		return nil, errNoEncontrado
	}
	return b, nil
}

func (a *almacenEnMemoria) ActualizarBoveda(_ context.Context, id string, blob []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.boveda[id] = blob
	return nil
}

func (a *almacenEnMemoria) BorrarBoveda(_ context.Context, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.boveda, id)
	return nil
}

func (a *almacenEnMemoria) GuardarConexion(_ context.Context, c modelos.Conexion) (modelos.Conexion, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.conexiones = append(a.conexiones, c)
	return c, nil
}

func (a *almacenEnMemoria) ConexionesDe(_ context.Context, _ string, slug string) ([]modelos.Conexion, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []modelos.Conexion
	for _, c := range a.conexiones {
		if slug == "" || c.Slug == slug {
			out = append(out, c)
		}
	}
	return out, nil
}

func (a *almacenEnMemoria) ConexionDeUno(ctx context.Context, ownerID, slug string) (modelos.Conexion, error) {
	c, err := a.ConexionesDe(ctx, ownerID, slug)
	if err != nil || len(c) == 0 {
		return modelos.Conexion{}, errNoEncontrado
	}
	return c[0], nil
}

func (a *almacenEnMemoria) MarcarError(_ context.Context, _, _ string) error { return nil }

func (a *almacenEnMemoria) RevocarConexion(_ context.Context, _ string, slug string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, c := range a.conexiones {
		if c.Slug == slug && c.Revocada == nil {
			ahora := time.Now()
			a.conexiones[i].Revocada = &ahora
			if c.BovedaID != nil {
				return *c.BovedaID, nil
			}
			return "", nil
		}
	}
	return "", repositorios.ErrSinConexion
}

// GuardarConexionPropia imita la clave real: el endpoint, no la cuenta.
func (a *almacenEnMemoria) GuardarConexionPropia(_ context.Context, c modelos.Conexion) (modelos.Conexion, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, previa := range a.conexiones {
		if previa.Endpoint != "" && previa.Endpoint == c.Endpoint && previa.Revocada == nil {
			c.ID = previa.ID
			a.conexiones[i] = c
			return c, nil
		}
	}
	a.orden++
	// el id real es uuid: un falso con otro formato esconde justo los fallos
	// de validacion que tiene que reproducir
	c.ID = uuid.NewString()
	a.conexiones = append(a.conexiones, c)
	return c, nil
}

func (a *almacenEnMemoria) RevocarConexionPorID(_ context.Context, _ string, id string) (string, error) {
	// el repositorio real valida el uuid antes de tocar la base
	if _, err := uuid.Parse(id); err != nil {
		return "", repositorios.ErrIDNoValido
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, c := range a.conexiones {
		if c.ID != id || c.Revocada != nil {
			continue
		}
		ahora := time.Now()
		a.conexiones[i].Revocada = &ahora
		if c.BovedaID != nil {
			return *c.BovedaID, nil
		}
		return "", nil
	}
	return "", repositorios.ErrSinConexion
}

func (a *almacenEnMemoria) CrearEstado(_ context.Context, e modelos.EstadoOAuth) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.estados[e.State] = e
	return nil
}

func (a *almacenEnMemoria) ConsumirEstado(_ context.Context, state string) (modelos.EstadoOAuth, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e, ok := a.estados[state]
	if !ok || e.Usado != nil || time.Now().After(e.ExpiraEn) {
		return modelos.EstadoOAuth{}, errNoEncontrado
	}
	ahora := time.Now()
	e.Usado = &ahora
	a.estados[state] = e
	return e, nil
}

// sinRed es un *http.Client que no hace peticiones.
//
// un test unitario que sale a internet es fragil (falla sin conexion) y lento
// (7 s esperando el timeout de un .well-known que no existe).
func sinRed() *http.Client {
	return &http.Client{Transport: transporteSinRed{}}
}

// transporteSinRed corta cualquier peticion.
type transporteSinRed struct{}

func (transporteSinRed) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("sin red en las pruebas")
}

// credsFijas devuelve unas credenciales para cualquier app.
type credsFijas struct{}

func (credsFijas) CredencialesDe(string) (servicios.Credenciales, bool) {
	return servicios.Credenciales{ClienteID: "id-de-prueba", ClienteSecreto: "secreto"}, true
}

// servicioDePrueba arma el servicio con boveda y almacen.
func servicioDePrueba(t *testing.T, almacen *almacenEnMemoria) *servicios.ServicioApps {
	t.Helper()
	clave := make([]byte, 32)
	if _, err := rand.Read(clave); err != nil {
		t.Fatal(err)
	}
	bov, err := servicios.NuevaBoveda(base64.StdEncoding.EncodeToString(clave))
	if err != nil {
		t.Fatal(err)
	}
	return &servicios.ServicioApps{
		Almacen:     almacen,
		Boveda:      bov,
		Creds:       credsFijas{},
		CallbackURL: "https://crm.ejemplo.com/api/apps/callback",
		// sin red: un test unitario no puede pedir el .well-known de google
		// (tarda segundos y falla sin internet). este cliente corta al instante
		MCP: &servicios.ClienteMCP{HTTP: sinRed()},
		// y con metadata propia para la app mcp del catalogo real
	}
}

// TestLaURLDeAutorizacionLlevaPKCE: sin code_challenge no hay pkce.
func TestLaURLDeAutorizacionLlevaPKCE(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	cruda, err := s.AutorizarURL(context.Background(), "dueno", "googlesheets")
	if err != nil {
		t.Fatalf("no pude armar la url: %v", err)
	}

	u, err := url.Parse(cruda)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()

	if q.Get("code_challenge") == "" {
		t.Error("la url no lleva code_challenge")
	}
	if q.Get("code_challenge_method") != "S256" {
		t.Errorf("el metodo es %q, tiene que ser S256", q.Get("code_challenge_method"))
	}
	if q.Get("state") == "" {
		t.Error("la url no lleva state")
	}
	if q.Get("client_secret") != "" {
		t.Error("la url lleva el client_secret: no puede viajar en el navegador")
	}

	// google exige los dos: sin ellos no hay refresh_token
	if q.Get("access_type") != "offline" {
		t.Errorf("access_type es %q, google exige offline", q.Get("access_type"))
	}
	if q.Get("prompt") != "consent" {
		t.Errorf("prompt es %q, google exige consent", q.Get("prompt"))
	}

	// y el state quedo guardado con su verificador
	if len(almacen.estados) != 1 {
		t.Fatalf("hay %d states guardados, esperaba 1", len(almacen.estados))
	}
	for _, e := range almacen.estados {
		if e.Verificador == "" {
			t.Error("el verificador pkce no se guardo: el canje fallaria")
		}
		if e.OwnerID != "dueno" {
			t.Errorf("el state es de %q", e.OwnerID)
		}
	}
}

// TestTwoAutorizacionesDanStatesDistintos: el state no se repite.
func TestTwoAutorizacionesDanStatesDistintos(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)
	// gmail es mcp: sin descubrimiento hace falta metadata previa
	almacen.meta["https://gmailmcp.googleapis.com/mcp/v1"] = modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://accounts.google.com/o/oauth2/v2/auth",
		TokenEndpoint:         "https://oauth2.googleapis.com/token",
	}

	a, errA := s.AutorizarURL(context.Background(), "dueno", "gmail")
	if errA != nil {
		t.Fatalf("la primera autorizacion fallo: %v", errA)
	}
	b, errB := s.AutorizarURL(context.Background(), "dueno", "gmail")
	if errB != nil {
		t.Fatalf("la segunda autorizacion fallo: %v", errB)
	}

	ua, _ := url.Parse(a)
	ub, _ := url.Parse(b)

	if ua.Query().Get("state") == ub.Query().Get("state") {
		t.Fatal("dos autorizaciones comparten state")
	}
	if ua.Query().Get("code_challenge") == ub.Query().Get("code_challenge") {
		t.Fatal("dos autorizaciones comparten code_challenge")
	}
}

// TestUnaAppSinCredencialesNoAutoriza: sin client_id no hay nada que hacer.
func TestUnaAppSinCredencialesNoAutoriza(t *testing.T) {
	s := servicioDePrueba(t, nuevoAlmacen())
	s.Creds = nil

	if _, err := s.AutorizarURL(context.Background(), "dueno", "gmail"); err == nil {
		t.Fatal("autorizo sin credenciales")
	}
}

// TestUnaAppQueNoExisteNoAutoriza.
func TestUnaAppQueNoExisteNoAutoriza(t *testing.T) {
	s := servicioDePrueba(t, nuevoAlmacen())

	if _, err := s.AutorizarURL(context.Background(), "dueno", "inventada"); err == nil {
		t.Fatal("autorizo una app que no esta en el catalogo")
	}
}

// TestElCallbackGuardaCifrado es el camino bueno de punta a punta.
func TestElCallbackGuardaCifrado(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	// un proveedor de mentira que devuelve tokens
	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") != "codigo-bueno" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"ya29.secreto","refresh_token":"1//refresco",
			"token_type":"Bearer","expires_in":3600,"scope":"gmail.readonly"}`))
	}))
	defer proveedor.Close()

	s.HTTP = proveedor.Client()
	// el proveedor de prueba vive en 127.0.0.1, que el filtro ssrf bloquea a
	// proposito. se abre solo aqui
	s.PermitirEndpointPrivado = true

	// apuntar la app directa al proveedor de prueba
	appOriginal, _ := servicios.AppPorSlug("googlesheets")
	servicios.Catalogo = []servicios.App{{
		Slug: "prueba", Nombre: "Prueba", Transporte: servicios.TransporteDirecto,
		Endpoint: proveedor.URL, Autorizar: proveedor.URL + "/auth",
		Token: proveedor.URL + "/token",
	}, appOriginal}
	t.Cleanup(func() { servicios.Catalogo = []servicios.App{appOriginal} })

	// un state valido
	state := "state-bueno"
	_ = almacen.CrearEstado(context.Background(), modelos.EstadoOAuth{
		State: state, OwnerID: "dueno", Slug: "prueba",
		RedirectURI: s.CallbackURL, Verificador: "verificador",
		ExpiraEn: time.Now().Add(10 * time.Minute),
	})

	c, err := s.Callback(context.Background(), "codigo-bueno", state)
	if err != nil {
		t.Fatalf("el callback fallo: %v", err)
	}
	if c.Slug != "prueba" {
		t.Errorf("la conexion es de %q", c.Slug)
	}
	if c.BovedaID == nil {
		t.Fatal("la conexion no apunta a la boveda")
	}

	// y el blob guardado no lleva el token en claro
	blob, _ := almacen.LeerBoveda(context.Background(), *c.BovedaID)
	if strings.Contains(string(blob), "ya29.secreto") {
		t.Fatal("el token esta en claro en la boveda")
	}

	// pero se descifra
	tokens, err := s.TokensDe(context.Background(), c)
	if err != nil {
		t.Fatalf("no pude leer los tokens: %v", err)
	}
	if tokens.AccessToken != "ya29.secreto" {
		t.Errorf("el access token es %q", tokens.AccessToken)
	}
	if tokens.RefreshToken != "1//refresco" {
		t.Errorf("el refresh token es %q", tokens.RefreshToken)
	}
	if len(tokens.Scopes) != 1 || tokens.Scopes[0] != "gmail.readonly" {
		t.Errorf("los scopes son %v", tokens.Scopes)
	}
}

// TestElCallbackRechazaUnStateInvalido: es la unica proteccion del endpoint.
func TestElCallbackRechazaUnStateInvalido(t *testing.T) {
	s := servicioDePrueba(t, nuevoAlmacen())

	if _, err := s.Callback(context.Background(), "codigo", "state-inventado"); err == nil {
		t.Fatal("acepto un state que no existe")
	}
}

// TestElCallbackRechazaUnStateYaUsado.
func TestElCallbackRechazaUnStateYaUsado(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	_ = almacen.CrearEstado(context.Background(), modelos.EstadoOAuth{
		State: "state-usado", OwnerID: "dueno", Slug: "googlesheets",
		RedirectURI: s.CallbackURL, ExpiraEn: time.Now().Add(time.Minute),
	})
	// gastarlo
	_, _ = almacen.ConsumirEstado(context.Background(), "state-usado")

	if _, err := s.Callback(context.Background(), "codigo", "state-usado"); err == nil {
		t.Fatal("acepto un state ya gastado: seria csrf")
	}
}

// TestElCallbackSinCodeFalla.
func TestElCallbackSinCodeFalla(t *testing.T) {
	s := servicioDePrueba(t, nuevoAlmacen())

	if _, err := s.Callback(context.Background(), "  ", "state"); err == nil {
		t.Fatal("acepto un callback sin code")
	}
}

// TestSinBovedaNoSePuedeConectar: mejor decir que no que guardar en claro.
func TestSinBovedaNoSePuedeConectar(t *testing.T) {
	s := servicioDePrueba(t, nuevoAlmacen())
	s.Boveda = nil

	if _, err := s.Callback(context.Background(), "codigo", "state"); err == nil {
		t.Fatal("conecto sin boveda")
	}
}

// TestElProveedorQueFallaNoGuardaNada.
func TestElProveedorQueFallaNoGuardaNada(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"codigo vencido"}`))
	}))
	defer proveedor.Close()
	s.HTTP = proveedor.Client()
	s.PermitirEndpointPrivado = true

	servicios.Catalogo = []servicios.App{{
		Slug: "prueba", Nombre: "Prueba", Transporte: servicios.TransporteDirecto,
		Endpoint: proveedor.URL, Autorizar: proveedor.URL + "/auth",
		Token: proveedor.URL + "/token",
	}}
	original := servicios.Catalogo
	t.Cleanup(func() { servicios.Catalogo = original })

	_ = almacen.CrearEstado(context.Background(), modelos.EstadoOAuth{
		State: "s", OwnerID: "dueno", Slug: "prueba",
		RedirectURI: s.CallbackURL, ExpiraEn: time.Now().Add(time.Minute),
	})

	if _, err := s.Callback(context.Background(), "codigo-malo", "s"); err == nil {
		t.Fatal("el callback paso con un proveedor que devolvio 400")
	}
	if len(almacen.conexiones) != 0 {
		t.Errorf("guardo %d conexiones de un canje fallido", len(almacen.conexiones))
	}
	if len(almacen.boveda) != 0 {
		t.Errorf("guardo %d blobs de un canje fallido", len(almacen.boveda))
	}
}

// TestCancelarUnaAppBorraSusTokens.
func TestCancelarUnaAppBorraSusTokens(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	id, _ := almacen.GuardarEnBoveda(context.Background(), "dueno", "x", []byte("cifrado"))
	almacen.conexiones = append(almacen.conexiones, modelos.Conexion{
		OwnerID: "dueno", Slug: "gmail", BovedaID: &id,
	})

	if err := s.Revocar(context.Background(), "dueno", "gmail"); err != nil {
		t.Fatalf("revocar fallo: %v", err)
	}

	if _, ok := almacen.boveda[id]; ok {
		t.Error("el blob de tokens sigue guardado tras revocar")
	}
}

// TestListarDiceQueEstaConectadaYQueLeFaltaConfigurar.
func TestListarDiceQueEstaConectadaYQueLeFaltaConfigurar(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	id := "b"
	almacen.boveda[id] = []byte("x")
	almacen.conexiones = append(almacen.conexiones, modelos.Conexion{
		OwnerID: "dueno", Slug: "gmail", CuentaMail: "yo@ejemplo.com", BovedaID: &id,
	})

	lista, err := s.Listar(context.Background(), "dueno")
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != len(servicios.Catalogo) {
		t.Errorf("listo %d apps, el catalogo tiene %d", len(lista), len(servicios.Catalogo))
	}

	for _, e := range lista {
		if e.App.Slug == "gmail" {
			if !e.Conectada {
				t.Error("gmail aparece sin conectar")
			}
			if e.Cuenta != "yo@ejemplo.com" {
				t.Errorf("la cuenta es %q", e.Cuenta)
			}
		}
		if !e.Configurada {
			t.Errorf("%s aparece sin configurar y las credenciales son fijas", e.App.Slug)
		}
	}
}

// TestElFiltroSSRFNoSeAbreSolo es el guardian del §16.4.
//
// PermitirEndpointPrivado existe para que los tests puedan usar 127.0.0.1. Si
// alguien lo cablea a una variable de entorno, un catalogo manipulado alcanza
// la metadata de la nube. Aqui se comprueba que por defecto esta apagado y que
// el servicio de produccion no lo enciende.
func TestElFiltroSSRFNoSeAbreSolo(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	if s.PermitirEndpointPrivado {
		t.Fatal("el servicio arranca con el filtro ssrf abierto")
	}

	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("el servicio llego a conectar con un endpoint privado")
		_, _ = w.Write([]byte(`{"access_token":"no-deberia"}`))
	}))
	defer proveedor.Close()
	s.HTTP = proveedor.Client()

	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "prueba", Nombre: "Prueba", Transporte: servicios.TransporteDirecto,
		Endpoint: proveedor.URL, Autorizar: proveedor.URL + "/auth",
		Token: proveedor.URL + "/token",
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	_ = almacen.CrearEstado(context.Background(), modelos.EstadoOAuth{
		State: "s", OwnerID: "dueno", Slug: "prueba",
		RedirectURI: s.CallbackURL, ExpiraEn: time.Now().Add(time.Minute),
	})

	// sin PermitirEndpointPrivado, el canje tiene que rebotar antes de salir
	if _, err := s.Callback(context.Background(), "codigo", "s"); err == nil {
		t.Fatal("conecto con un endpoint privado sin permiso")
	}
	if len(almacen.conexiones) != 0 {
		t.Error("guardo una conexion a un endpoint privado")
	}
}

// GuardarMetadataOAuth guarda la metadata descubierta.
func (a *almacenEnMemoria) GuardarMetadataOAuth(_ context.Context, endpoint string, m modelos.MetadataOAuth) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.meta[endpoint] = m
	return nil
}

// MetadataOAuthDe lee la metadata guardada.
func (a *almacenEnMemoria) MetadataOAuthDe(_ context.Context, endpoint string) (modelos.MetadataOAuth, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	m, ok := a.meta[endpoint]
	if !ok {
		return modelos.MetadataOAuth{}, errNoEncontrado
	}
	return m, nil
}

// GuardarHerramientas reemplaza las herramientas de un servidor.
func (a *almacenEnMemoria) GuardarHerramientas(_ context.Context, endpoint string, hs []modelos.HerramientaDescubierta) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tools[endpoint] = hs
	return nil
}

// HerramientasDe devuelve las herramientas de un servidor.
func (a *almacenEnMemoria) HerramientasDe(_ context.Context, endpoint string) ([]modelos.HerramientaDescubierta, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tools[endpoint], nil
}

// TestAutorizarUnaAppMCPDescubreSusEndpoints es el punto del §16.1.
//
// en la ruta mcp el catalogo NO tiene endpoints oauth: los publica el
// servidor. si esto no funciona, toda la ruta A queda en humo.
func TestAutorizarUnaAppMCPDescubreSusEndpoints(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/oauth-authorization-server" {
			_, _ = w.Write([]byte(`{
				"issuer":"https://mcp.prueba.test",
				"authorization_endpoint":"https://mcp.prueba.test/authorize",
				"token_endpoint":"https://mcp.prueba.test/token",
				"scopes_supported":["mcp:read"]
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer proveedor.Close()

	s.MCP = &servicios.ClienteMCP{HTTP: proveedor.Client(), PermitirEndpointPrivado: true}

	// una app mcp apuntando al proveedor de prueba
	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "pruebamcp", Nombre: "Prueba MCP", Transporte: servicios.TransporteMCP,
		Endpoint: proveedor.URL + "/mcp",
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	cruda, err := s.AutorizarURL(context.Background(), "dueno", "pruebamcp")
	if err != nil {
		t.Fatalf("no pude autorizar: %v", err)
	}

	u, _ := url.Parse(cruda)
	if u.Host != "mcp.prueba.test" {
		t.Errorf("fue a %q, esperaba el endpoint descubierto", u.Host)
	}
	if u.Query().Get("scope") != "mcp:read" {
		t.Errorf("los scopes son %q, esperaba los del .well-known", u.Query().Get("scope"))
	}

	// y quedo guardada la metadata
	if len(almacen.meta) != 1 {
		t.Errorf("no se guardo la metadata descubierta")
	}
}

// TestUnaAppMCPUsaLaMetadataGuardadaSiElDescubrimientoFalla.
//
// un .well-known caido no puede dejar al dueño sin poder reconectar: para eso
// se guarda.
func TestUnaAppMCPUsaLaMetadataGuardadaSiElDescubrimientoFalla(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	endpoint := "https://mcp.caido.test/mcp"
	almacen.meta[endpoint] = modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.caido.test/authorize",
		TokenEndpoint:         "https://mcp.caido.test/token",
		ScopesSupported:       []string{"viejo:read"},
	}

	// el descubrimiento revienta: sin red no hay .well-known que pedir
	s.MCP = &servicios.ClienteMCP{HTTP: sinRed()}

	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "caidamcp", Nombre: "Caida MCP", Transporte: servicios.TransporteMCP,
		Endpoint: endpoint,
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	cruda, err := s.AutorizarURL(context.Background(), "dueno", "caidamcp")
	if err != nil {
		t.Fatalf("no uso la metadata guardada: %v", err)
	}

	u, _ := url.Parse(cruda)
	if u.Query().Get("scope") != "viejo:read" {
		t.Errorf("los scopes son %q, esperaba los guardados", u.Query().Get("scope"))
	}
}

// TestTrasConectarSeDescubrenLasHerramientas.
func TestTrasConectarSeDescubrenLasHerramientas(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"tk","token_type":"Bearer","expires_in":3600}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer proveedor.Close()

	s.HTTP = proveedor.Client()
	s.PermitirEndpointPrivado = true
	// el descubrimiento devuelve una herramienta
	s.Herramientas = func(_ context.Context, endpoint, token string) ([]modelos.HerramientaDescubierta, error) {
		if token != "tk" {
			t.Errorf("el descubrimiento uso el token %q", token)
		}
		return []modelos.HerramientaDescubierta{
			{RedirectURI: endpoint, Nombre: "leer", Esquema: []byte(`{"type":"object"}`)},
		}, nil
	}

	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "pruebamcp", Nombre: "Prueba MCP", Transporte: servicios.TransporteMCP,
		Endpoint: proveedor.URL + "/mcp", Autorizar: proveedor.URL + "/auth",
		Token: proveedor.URL + "/token",
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	_ = almacen.CrearEstado(context.Background(), modelos.EstadoOAuth{
		State: "s", OwnerID: "dueno", Slug: "pruebamcp",
		RedirectURI: s.CallbackURL, ExpiraEn: time.Now().Add(time.Minute),
	})

	if _, err := s.Callback(context.Background(), "codigo", "s"); err != nil {
		t.Fatalf("el callback fallo: %v", err)
	}

	hs := almacen.tools[proveedor.URL+"/mcp"]
	if len(hs) != 1 || hs[0].Nombre != "leer" {
		t.Errorf("no se guardaron las herramientas: %v", hs)
	}
}

// TestElCallbackDeUnaAppMCPCanjeaEnElEndpointDescubierto.
//
// bug real: `AutorizarURL` descubria los endpoints y los ponia en la copia
// local de la app, pero `Callback` volvia a leerla del catalogo, donde el
// endpoint de canje esta vacio para las apps mcp. el canje salia a "" y
// reventaba con "unsupported protocol scheme". el test de autorizacion pasaba
// porque solo miraba la url de ida.
func TestElCallbackDeUnaAppMCPCanjeaEnElEndpointDescubierto(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	var recibido string
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/oauth-authorization-server" {
			// los endpoints apuntan al propio servidor de prueba
			fmt.Fprintf(w, `{"authorization_endpoint":"%s/authorize","token_endpoint":"%s/token"}`,
				srv.URL, srv.URL)
			return
		}
		recibido = r.URL.Path
		_, _ = w.Write([]byte(`{"access_token":"tk","expires_in":3600}`))
	}))
	defer srv.Close()

	s.HTTP = srv.Client()
	s.PermitirEndpointPrivado = true
	s.MCP = &servicios.ClienteMCP{HTTP: srv.Client(), PermitirEndpointPrivado: true}

	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "pruebamcp", Nombre: "MCP", Transporte: servicios.TransporteMCP,
		// sin Autorizar ni Token: los publica el servidor
		Endpoint: srv.URL + "/mcp",
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	_ = almacen.CrearEstado(context.Background(), modelos.EstadoOAuth{
		State: "s", OwnerID: "dueno", Slug: "pruebamcp",
		RedirectURI: s.CallbackURL, ExpiraEn: time.Now().Add(time.Minute),
	})

	if _, err := s.Callback(context.Background(), "codigo", "s"); err != nil {
		t.Fatalf("el canje de una app mcp fallo: %v", err)
	}
	if recibido != "/token" {
		t.Errorf("canjeo en %q, esperaba /token", recibido)
	}
}
