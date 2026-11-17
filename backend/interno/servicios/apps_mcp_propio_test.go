package servicios_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// servidorPropio levanta un mcp falso y anota las cabeceras que recibe.
//
// el token viaja mal en muchisimos casos reales: `X-Api-Key` donde el servidor
// espera `Bearer` da un 401 que parece "token invalido" y no lo es.
type servidorPropio struct {
	*httptest.Server
	mu       sync.Mutex
	cabecera http.Header
	veces    int
	// herramientas que anuncia; nil = una sola
	herramientas []string
	estado       int
}

func nuevoServidorPropio(t *testing.T, herramientas ...string) *servidorPropio {
	t.Helper()
	s := &servidorPropio{herramientas: herramientas}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.cabecera = r.Header.Clone()
		s.veces++
		estado := s.estado
		s.mu.Unlock()

		if estado != 0 {
			w.WriteHeader(estado)
			_, _ = w.Write([]byte(`nope`))
			return
		}

		var pedido struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&pedido)
		w.Header().Set("Content-Type", "application/json")
		switch pedido.Method {
		case "initialize":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{}}}`))
		case "tools/list":
			nombres := s.herramientas
			if len(nombres) == 0 {
				nombres = []string{"leer"}
			}
			tools := make([]map[string]any, 0, len(nombres))
			for _, n := range nombres {
				tools = append(tools, map[string]any{
					"name":        n,
					"description": "de prueba",
					"inputSchema": map[string]any{"type": "object"},
				})
			}
			cuerpo, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0", "id": 2, "result": map[string]any{"tools": tools},
			})
			_, _ = w.Write(cuerpo)
		case "tools/call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"hola desde el mcp"}]}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// servicioConMCP habla con el servidor de prueba.
//
// hace falta pasarle su cliente porque httptest usa un certificado propio y el
// endpoint tiene que ser https: el filtro ssrf se salta porque 127.0.0.1 no es
// una direccion publica, cosa que en produccion se rechaza a proposito.
func servicioConMCP(t *testing.T, almacen *almacenEnMemoria, cliente *http.Client) *servicios.ServicioApps {
	t.Helper()
	s := servicioDePrueba(t, almacen)
	s.PermitirEndpointPrivado = true
	s.MCP = &servicios.ClienteMCP{HTTP: cliente, PermitirEndpointPrivado: true}
	return s
}

// TestUnServidorMCPPropioSeGuardaConSuToken.
func TestUnServidorMCPPropioSeGuardaConSuToken(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t, "leer", "escribir")
	s := servicioConMCP(t, almacen, mcp.Client())

	conexion, err := s.ConectarMCPPropio(context.Background(), "dueno",
		"Mi espacio", mcp.URL+"/mcp", servicios.AuthBearer, "secreto-123")
	if err != nil {
		t.Fatalf("no conecto: %v", err)
	}

	if conexion.Endpoint != mcp.URL+"/mcp" {
		t.Fatalf("endpoint = %q", conexion.Endpoint)
	}
	if conexion.Nombre != "Mi espacio" {
		t.Fatalf("nombre = %q", conexion.Nombre)
	}
	if conexion.Auth != servicios.AuthBearer {
		t.Fatalf("auth = %q", conexion.Auth)
	}
	if conexion.Slug != servicios.SlugParaEndpoint(mcp.URL+"/mcp") {
		t.Fatalf("slug = %q", conexion.Slug)
	}
	if conexion.Proveedor != "mcp" {
		t.Fatalf("proveedor = %q", conexion.Proveedor)
	}

	// el token se lee de la boveda, no de la fila
	tokens, err := s.TokensDe(context.Background(), conexion)
	if err != nil {
		t.Fatalf("no pude leer el token: %v", err)
	}
	if tokens.AccessToken != "secreto-123" {
		t.Fatalf("token = %q", tokens.AccessToken)
	}

	// las herramientas quedan guardadas en el primer intento: el primer turno
	// no tiene que descubrirlas
	herramientas, err := almacen.HerramientasDe(context.Background(), conexion.Endpoint)
	if err != nil || len(herramientas) != 2 {
		t.Fatalf("herramientas = %d (%v), esperaba 2", len(herramientas), err)
	}
}

// TestElTokenVaEnLaCabeceraQueToca.
func TestElTokenVaEnLaCabeceraQueToca(t *testing.T) {
	casos := []struct {
		auth     string
		cabecera string
		valor    string
	}{
		{servicios.AuthBearer, "Authorization", "Bearer tok"},
		{servicios.AuthAPIKey, "X-Api-Key", "tok"},
	}
	for _, caso := range casos {
		t.Run(caso.auth, func(t *testing.T) {
			almacen := nuevoAlmacen()
			mcp := nuevoServidorPropio(t)
			s := servicioConMCP(t, almacen, mcp.Client())

			if _, err := s.ConectarMCPPropio(context.Background(), "dueno", "x",
				mcp.URL, caso.auth, "tok"); err != nil {
				t.Fatalf("no conecto: %v", err)
			}
			mcp.mu.Lock()
			defer mcp.mu.Unlock()
			if got := mcp.cabecera.Get(caso.cabecera); got != caso.valor {
				t.Fatalf("%s = %q, esperaba %q", caso.cabecera, got, caso.valor)
			}
		})
	}
}

// TestUnServidorPropioNoAceptaOAuth: por oauth harian falta credenciales del
// proveedor y no hay registro dinamico, asi que se dice en vez de fallar luego.
func TestUnServidorPropioNoAceptaOAuth(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t)
	s := servicioConMCP(t, almacen, mcp.Client())

	_, err := s.ConectarMCPPropio(context.Background(), "dueno", "x",
		mcp.URL, servicios.AuthOAuth, "tok")
	if err == nil {
		t.Fatal("acepto oauth sin credenciales del proveedor")
	}
	if !strings.Contains(err.Error(), "token de acceso") {
		t.Fatalf("el mensaje no dice que hacer: %v", err)
	}
}

// TestUnServidorQueFallaNoSeGuarda: escribir antes de comprobar deja en la
// lista un servidor que nunca respondio.
func TestUnServidorQueFallaNoSeGuarda(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t)
	s := servicioConMCP(t, almacen, mcp.Client())
	mcp.estado = http.StatusInternalServerError

	if _, err := s.ConectarMCPPropio(context.Background(), "dueno", "roto",
		mcp.URL, servicios.AuthBearer, "tok"); err == nil {
		t.Fatal("guardo un servidor que devuelve 500")
	}
	if len(almacen.conexiones) != 0 {
		t.Fatalf("guardo %d conexiones", len(almacen.conexiones))
	}
	if len(almacen.boveda) != 0 {
		t.Fatalf("guardo %d blobs de token", len(almacen.boveda))
	}
}

// TestUnServidorSinHerramientasNoSeGuarda: conectar algo que no puede hacer
// nada solo ocupa sitio en la pantalla.
func TestUnServidorSinHerramientasNoSeGuarda(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[]}}`))
	}))
	defer mcp.Close()
	s := servicioConMCP(t, almacen, mcp.Client())

	if _, err := s.ConectarMCPPropio(context.Background(), "dueno", "vacio",
		mcp.URL, servicios.AuthBearer, "tok"); err == nil {
		t.Fatal("guardo un servidor sin herramientas")
	}
	if len(almacen.conexiones) != 0 {
		t.Fatalf("guardo %d conexiones", len(almacen.conexiones))
	}
}

// TestElEndpointTieneQueSerValido.
func TestElEndpointTieneQueSerValido(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioConMCP(t, almacen, http.DefaultClient)

	malos := map[string]string{
		"sin url":         "",
		"http":            "http://ejemplo.com/mcp",
		"con query":       "https://ejemplo.com/mcp?token=abc",
		"con fragmento":   "https://ejemplo.com/mcp#x",
		"con usuario":     "https://yo:clave@ejemplo.com/mcp",
		"sin servidor":    "https:///mcp",
		"no es una url":   "ejemplo.com/mcp",
		"demasiado larga": "https://ejemplo.com/" + strings.Repeat("a", servicios.LargoMaximoEndpoint),
	}
	for nombre, endpoint := range malos {
		t.Run(nombre, func(t *testing.T) {
			if _, err := s.ConectarMCPPropio(context.Background(), "dueno", "x", endpoint,
				servicios.AuthBearer, "tok"); err == nil {
				t.Fatalf("acepto %q", endpoint)
			}
		})
	}
	if len(almacen.conexiones) != 0 {
		t.Fatalf("guardo %d conexiones", len(almacen.conexiones))
	}
}

// TestNoSeConectaSinToken: el formulario tiene que pedirlo, no mandar vacio.
func TestNoSeConectaSinToken(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t)
	s := servicioConMCP(t, almacen, mcp.Client())

	if _, err := s.ConectarMCPPropio(context.Background(), "dueno", "x",
		mcp.URL, servicios.AuthBearer, "   "); err == nil {
		t.Fatal("acepto un token vacio")
	}
}

// TestReconectarElMismoEndpointActualiza: dos filas del mismo servidor son dos
// tokens que nadie sabe cual vale.
func TestReconectarElMismoEndpointActualiza(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t)
	s := servicioConMCP(t, almacen, mcp.Client())

	primera, err := s.ConectarMCPPropio(context.Background(), "dueno", "uno",
		mcp.URL, servicios.AuthBearer, "viejo")
	if err != nil {
		t.Fatal(err)
	}
	segunda, err := s.ConectarMCPPropio(context.Background(), "dueno", "dos",
		mcp.URL, servicios.AuthAPIKey, "nuevo")
	if err != nil {
		t.Fatal(err)
	}

	if len(almacen.conexiones) != 1 {
		t.Fatalf("quedaron %d conexiones", len(almacen.conexiones))
	}
	if segunda.Endpoint != primera.Endpoint {
		t.Fatalf("endpoint cambio: %q -> %q", primera.Endpoint, segunda.Endpoint)
	}
	tokens, err := s.TokensDe(context.Background(), segunda)
	if err != nil {
		t.Fatal(err)
	}
	if tokens.AccessToken != "nuevo" {
		t.Fatalf("token = %q, esperaba el nuevo", tokens.AccessToken)
	}
	if segunda.Nombre != "dos" || segunda.Auth != servicios.AuthAPIKey {
		t.Fatalf("no actualizo nombre/auth: %+v", segunda)
	}
}

// TestSlugParaEndpointEsEstable: el slug viaja a la interfaz y a la url del
// icono, asi que no puede cambiar entre llamadas.
func TestSlugParaEndpointEsEstable(t *testing.T) {
	uno := servicios.SlugParaEndpoint("https://ejemplo.com/mcp")
	if uno != servicios.SlugParaEndpoint(" https://ejemplo.com/mcp ") {
		t.Fatal("los espacios cambiaron el slug")
	}
	if uno == servicios.SlugParaEndpoint("https://otro.com/mcp") {
		t.Fatal("dos servidores distintos comparten slug")
	}
	if !strings.HasPrefix(uno, "mcp-") {
		t.Fatalf("slug = %q", uno)
	}
}

// TestElAgenteUsaUnServidorPropio: la conexion propia tiene que llegar al
// turno y poder ejecutar sus herramientas, o conectar no sirve de nada.
func TestElAgenteUsaUnServidorPropio(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t, "leer", "escribir")
	s := servicioConMCP(t, almacen, mcp.Client())

	conexion, err := s.ConectarMCPPropio(context.Background(), "dueno", "Mi mcp",
		mcp.URL, servicios.AuthBearer, "tok")
	if err != nil {
		t.Fatal(err)
	}

	a := &servicios.AdaptadorApps{Servicio: s, Almacen: almacen, MCP: s.MCP}
	lista, err := a.ListarApps(context.Background(), "dueno")
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 {
		t.Fatalf("el agente ve %d apps, esperaba 1", len(lista))
	}
	if lista[0].Slug != conexion.Slug || lista[0].Nombre != "Mi mcp" {
		t.Fatalf("el agente ve %+v", lista[0])
	}
	if len(lista[0].Herramientas) != 2 {
		t.Fatalf("el agente ve %d herramientas", len(lista[0].Herramientas))
	}

	texto, err := a.LlamarApp(context.Background(), "dueno", conexion.Slug, "leer", nil)
	if err != nil {
		t.Fatalf("no pude llamar: %v", err)
	}
	if texto != "hola desde el mcp" {
		t.Fatalf("texto = %q", texto)
	}

	// una herramienta que el servidor no anuncio no se llama
	if _, err := a.LlamarApp(context.Background(), "dueno", conexion.Slug, "inventada", nil); err == nil {
		t.Fatal("llamo a una herramienta no expuesta")
	}
}

// TestUnServidorPublicoSinToken: hay mcps abiertos; exigirles un token
// inventado solo hace que el dueño pegue algo que sobra.
func TestUnServidorPublicoSinToken(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t, "buscar")
	s := servicioConMCP(t, almacen, mcp.Client())

	conexion, err := s.ConectarMCPPropio(context.Background(), "dueno", "Público",
		mcp.URL, servicios.AuthNinguna, "")
	if err != nil {
		t.Fatalf("no conecto: %v", err)
	}
	if conexion.Auth != servicios.AuthNinguna {
		t.Fatalf("auth = %q", conexion.Auth)
	}
	mcp.mu.Lock()
	defer mcp.mu.Unlock()
	if got := mcp.cabecera.Get("Authorization"); got != "" {
		t.Fatalf("mando Authorization %q a un servidor abierto", got)
	}
	if got := mcp.cabecera.Get("X-Api-Key"); got != "" {
		t.Fatalf("mando X-Api-Key %q a un servidor abierto", got)
	}
}

// TestDesconectarDosVecesNoEsUnError: el boton se pulsa dos veces (la lista
// tarda en refrescar) y la segunda no puede decir que la app se niega.
func TestDesconectarDosVecesNoEsUnError(t *testing.T) {
	almacen := nuevoAlmacen()
	mcp := nuevoServidorPropio(t, "buscar")
	s := servicioConMCP(t, almacen, mcp.Client())

	conexion, err := s.ConectarMCPPropio(context.Background(), "dueno", "Propio",
		mcp.URL, servicios.AuthBearer, "token")
	if err != nil {
		t.Fatalf("no conecto: %v", err)
	}

	if err := s.RevocarCuenta(context.Background(), "dueno", conexion.ID); err != nil {
		t.Fatalf("la primera desconexion fallo: %v", err)
	}
	// la segunda llega cuando ya no hay fila viva: es el resultado que se pedia
	if err := s.RevocarCuenta(context.Background(), "dueno", conexion.ID); err != nil {
		t.Fatalf("desconectar dos veces fallo: %v", err)
	}
}

// TestElIDInvalidoNoSeConfundeConUnFallo: un id que no es uuid es un problema
// de la peticion, y el servicio lo deja pasar tal cual para que la pantalla no
// diga "no pude desconectar" cuando en realidad sobra un campo.
func TestElIDInvalidoNoSeConfundeConUnFallo(t *testing.T) {
	almacen := nuevoAlmacen()
	s := &servicios.ServicioApps{Almacen: almacen}

	err := s.RevocarCuenta(context.Background(), "dueno", "no-es-uuid")
	if !errors.Is(err, repositorios.ErrIDNoValido) {
		t.Fatalf("err = %v, esperaba ErrIDNoValido", err)
	}
}
