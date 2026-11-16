package servicios_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"crm-wa/backend/interno/servicios"
)

// servidorMCP simula un servidor mcp remoto.
type servidorMCP struct {
	*httptest.Server
	vistas []string
}

func nuevoServidorMCP(t *testing.T) *servidorMCP {
	t.Helper()
	s := &servidorMCP{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/oauth-authorization-server" {
			_, _ = w.Write([]byte(`{
				"issuer":"https://mcp.ejemplo.test",
				"authorization_endpoint":"https://mcp.ejemplo.test/authorize",
				"token_endpoint":"https://mcp.ejemplo.test/token",
				"scopes_supported":["read","write"]
			}`))
			return
		}

		var peticion struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&peticion)
		s.vistas = append(s.vistas, peticion.Method)

		responder := func(result any) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": peticion.ID, "result": result,
			})
		}

		switch peticion.Method {
		case "initialize":
			responder(map[string]any{
				"protocolVersion": servicios.VersionMCP,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"authScopes":      []string{"read"},
			})
		case "tools/list":
			responder(map[string]any{"tools": []map[string]any{
				{"name": "leer_correo", "description": "lee un correo",
					"inputSchema": map[string]any{"type": "object"}},
				{"name": "sin_esquema", "description": "no trae inputSchema"},
			}})
		case "tools/call":
			responder(map[string]any{"content": []map[string]any{
				{"type": "text", "text": "resultado de la herramienta"},
			}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": peticion.ID,
				"error": map[string]any{"code": -32601, "message": "metodo desconocido"},
			})
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func clienteDePrueba(s *servidorMCP) *servicios.ClienteMCP {
	return &servicios.ClienteMCP{
		HTTP:                    s.Client(),
		PermitirEndpointPrivado: true,
	}
}

// TestElClienteMCPListaHerramientas.
func TestElClienteMCPListaHerramientas(t *testing.T) {
	s := nuevoServidorMCP(t)
	c := clienteDePrueba(s)

	hs, err := c.Herramientas(context.Background(), s.URL, "token")
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if len(hs) != 2 {
		t.Fatalf("listo %d herramientas, esperaba 2", len(hs))
	}
	if hs[0].Nombre != "leer_correo" {
		t.Errorf("el nombre es %q", hs[0].Nombre)
	}
	// al que no trae esquema se le pone uno vacio valido
	if string(hs[1].Esquema) != `{"type":"object","properties":{}}` {
		t.Errorf("el esquema por defecto es %s", hs[1].Esquema)
	}
	// y el endpoint queda guardado para saber de donde vino
	if hs[0].RedirectURI != s.URL {
		t.Errorf("el origen es %q", hs[0].RedirectURI)
	}
}

// TestElClienteMCPLlamaHerramientas.
func TestElClienteMCPLlamaHerramientas(t *testing.T) {
	s := nuevoServidorMCP(t)
	c := clienteDePrueba(s)

	texto, err := c.Llamar(context.Background(), s.URL, "token", "leer_correo",
		map[string]any{"id": "123"})
	if err != nil {
		t.Fatalf("no pude llamar: %v", err)
	}
	if texto != "resultado de la herramienta" {
		t.Errorf("el texto es %q", texto)
	}
}

// TestElClienteMCPDescuelgaElToken: si el 401 no se distingue, el agente
// reporta "integracion rota" cuando solo habia que reconectar.
func TestElClienteMCPDetecta401(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
	}))
	defer s.Close()

	c := &servicios.ClienteMCP{HTTP: s.Client(), PermitirEndpointPrivado: true}

	_, err := c.Herramientas(context.Background(), s.URL, "token-malo")
	if err == nil {
		t.Fatal("un 401 no devolvio error")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("el error no nombra el 401: %v", err)
	}
}

// TestElClienteMCPEntiendeSSE: algunos servidores responden por stream.
func TestElClienteMCPEntiendeSSE(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1," +
			"\"result\":{\"tools\":[{\"name\":\"uno\"}]}}\n\n"))
	}))
	defer s.Close()

	c := &servicios.ClienteMCP{HTTP: s.Client(), PermitirEndpointPrivado: true}

	hs, err := c.Herramientas(context.Background(), s.URL, "token")
	if err != nil {
		t.Fatalf("no entendio el sse: %v", err)
	}
	if len(hs) != 1 || hs[0].Nombre != "uno" {
		t.Errorf("leyo %v", hs)
	}
}

// TestElClienteMCPDescubreElEndpointOAuth.
func TestElClienteMCPDescubreElEndpointOAuth(t *testing.T) {
	s := nuevoServidorMCP(t)
	c := clienteDePrueba(s)

	meta, err := c.DescubrirOAuth(context.Background(), s.URL+"/mcp")
	if err != nil {
		t.Fatalf("no pude descubrir: %v", err)
	}
	if meta.AuthorizationEndpoint != "https://mcp.ejemplo.test/authorize" {
		t.Errorf("el endpoint de autorizacion es %q", meta.AuthorizationEndpoint)
	}
	if meta.TokenEndpoint != "https://mcp.ejemplo.test/token" {
		t.Errorf("el endpoint de canje es %q", meta.TokenEndpoint)
	}
}

// TestElClienteMCPIniciarDevuelveScopes.
func TestElClienteMCPIniciarDevuelveScopes(t *testing.T) {
	s := nuevoServidorMCP(t)
	c := clienteDePrueba(s)

	scopes, err := c.Iniciar(context.Background(), s.URL, "token")
	if err != nil {
		t.Fatalf("initialize fallo: %v", err)
	}
	if len(scopes) != 1 || scopes[0] != "read" {
		t.Errorf("los scopes son %v", scopes)
	}
}

// TestElClienteMCPRespetaElFiltroSSRF: como el servicio de apps.
func TestElClienteMCPRespetaElFiltroSSRF(t *testing.T) {
	s := nuevoServidorMCP(t)

	// sin PermitirEndpointPrivado, 127.0.0.1 tiene que rebotar
	c := &servicios.ClienteMCP{HTTP: s.Client()}

	if _, err := c.Herramientas(context.Background(), s.URL, "token"); err == nil {
		t.Fatal("el cliente mcp fue a un endpoint privado")
	}
	if len(s.vistas) != 0 {
		t.Errorf("el servidor recibio %d peticiones que no debieron salir", len(s.vistas))
	}
}
