package servicios_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// El cliente dinámico de un servidor MCP es el dueño de los tokens ya emitidos:
// si se vuelve a registrar, el refresh_token deja de valer ("client id
// mismatch") y la conexión se queda muerta sin que se note por qué.
//
// Estas pruebas fijan que el cliente registrado no se toca otra vez y que la
// metadata guardada nunca se pisa con un client_id vacío.

func TestNoSeRegistraUnClienteNuevoSiYaHayUnoGuardado(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)
	// Sin credenciales fijas: el cliente que vale es el que se registró
	// antes, que es el dueño de los tokens ya emitidos.
	s.Creds = nil

	registros := 0
	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/.well-known/oauth-authorization-server":
			_, _ = w.Write([]byte(`{
				"issuer":"https://mcp.prueba.test",
				"authorization_endpoint":"https://mcp.prueba.test/authorize",
				"token_endpoint":"https://mcp.prueba.test/token",
				"registration_endpoint":"` + "PLACEHOLDER" + `",
				"scopes_supported":["mcp:read"]
			}`))
		case r.URL.Path == "/register":
			registros++
			_, _ = w.Write([]byte(`{"client_id":"cliente-nuevo","client_secret":"secreto"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer proveedor.Close()

	s.MCP = &servicios.ClienteMCP{HTTP: proveedor.Client(), PermitirEndpointPrivado: true}

	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "pruebamcp", Nombre: "Prueba MCP", Transporte: servicios.TransporteMCP,
		Endpoint: proveedor.URL + "/mcp",
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	endpoint := proveedor.URL + "/mcp"
	// El cliente que ya se registró antes: este es el dueño de los tokens.
	almacen.meta[endpoint] = modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.prueba.test/authorize",
		TokenEndpoint:         "https://mcp.prueba.test/token",
		ClientID:              "cliente-original",
		ClientSecret:          "secreto-original",
	}

	cruda, err := s.AutorizarURL(context.Background(), "dueno", "pruebamcp")
	if err != nil {
		t.Fatalf("no pude autorizar: %v", err)
	}

	if registros != 0 {
		t.Fatalf("se registró un cliente nuevo (registros: %d): el refresh_token de los tokens ya emitidos deja de valer", registros)
	}

	u, _ := url.Parse(cruda)
	if u.Query().Get("client_id") != "cliente-original" {
		t.Fatalf("la autorización usó %q en vez del cliente ya registrado", u.Query().Get("client_id"))
	}
}

func TestLaMetadataGuardadaNoSePisaConUnClienteVacio(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)

	proveedor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/oauth-authorization-server" {
			_, _ = w.Write([]byte(`{
				"issuer":"https://mcp.prueba.test",
				"authorization_endpoint":"https://mcp.prueba.test/authorize",
				"token_endpoint":"https://mcp.prueba.test/token"
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer proveedor.Close()

	s.MCP = &servicios.ClienteMCP{HTTP: proveedor.Client(), PermitirEndpointPrivado: true}

	original := servicios.Catalogo
	servicios.Catalogo = []servicios.App{{
		Slug: "pruebamcp", Nombre: "Prueba MCP", Transporte: servicios.TransporteMCP,
		Endpoint: proveedor.URL + "/mcp",
	}}
	t.Cleanup(func() { servicios.Catalogo = original })

	endpoint := proveedor.URL + "/mcp"
	almacen.meta[endpoint] = modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.prueba.test/authorize",
		TokenEndpoint:         "https://mcp.prueba.test/token",
		ClientID:              "cliente-original",
		ClientSecret:          "secreto-original",
	}

	if _, err := s.AutorizarURL(context.Background(), "dueno", "pruebamcp"); err != nil {
		t.Fatalf("no pude autorizar: %v", err)
	}

	guardada := almacen.meta[endpoint]
	if guardada.ClientID != "cliente-original" {
		t.Fatalf("el cliente guardado quedó en %q", guardada.ClientID)
	}
	if !strings.Contains(guardada.AuthorizationEndpoint, "authorize") {
		t.Fatalf("no se refrescaron los endpoints: %+v", guardada)
	}
}
