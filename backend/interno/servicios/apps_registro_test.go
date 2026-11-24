package servicios_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

func TestRegistrarClienteSeInscribeYDevuelveElID(t *testing.T) {
	var peticion map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(cuerpo, &peticion)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"client_id":"id-de-rous"}`))
	}))
	defer api.Close()

	c := &servicios.ClienteMCP{HTTP: api.Client(), PermitirEndpointPrivado: true}
	id, secreto, err := c.RegistrarCliente(context.Background(),
		api.URL+"/register", "https://ros.ejemplo.com/api/apps/callback")
	if err != nil {
		t.Fatal(err)
	}
	if id != "id-de-rous" || secreto != "" {
		t.Errorf("el registro devolvió id=%q secreto=%q", id, secreto)
	}
	if peticion["client_name"] != "Rous ✨" {
		t.Errorf("el registro no lleva el nombre: %v", peticion["client_name"])
	}
	if peticion["token_endpoint_auth_method"] != "none" {
		t.Errorf("el registro pide auth_method %v", peticion["token_endpoint_auth_method"])
	}
	uris, _ := peticion["redirect_uris"].([]any)
	if len(uris) != 1 || uris[0] != "https://ros.ejemplo.com/api/apps/callback" {
		t.Errorf("el registro lleva redirect_uris %v", uris)
	}
}

func TestRegistrarClienteRechazaUnRegistroRoto(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusBadRequest)
	}))
	defer api.Close()

	c := &servicios.ClienteMCP{HTTP: api.Client(), PermitirEndpointPrivado: true}
	if _, _, err := c.RegistrarCliente(context.Background(), api.URL, "https://ros.ejemplo.com/cb"); err == nil {
		t.Fatal("registró contra un servidor roto")
	}
}

func TestElClienteRegistradoAutorizaSinCredencialesFijas(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)
	s.Creds = nil
	almacen.meta["https://mcp.notion.com/mcp"] = modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.ejemplo.com/authorize",
		TokenEndpoint:         "https://mcp.ejemplo.com/token",
		ClientID:              "id-de-rous",
	}

	cruda, err := s.AutorizarURL(context.Background(), "dueno", "notion")
	if err != nil {
		t.Fatalf("no pude armar la url: %v", err)
	}
	q, _ := url.Parse(cruda)
	if q.Query().Get("client_id") != "id-de-rous" {
		t.Errorf("la autorización lleva client_id %q", q.Query().Get("client_id"))
	}
	if q.Query().Get("resource") != "https://mcp.notion.com/mcp" {
		t.Errorf("la autorización lleva resource %q", q.Query().Get("resource"))
	}
	if q.Query().Get("scope") != "default" {
		t.Errorf("el scope es %q", q.Query().Get("scope"))
	}
}

func TestLasCredencialesFijasGananAlClienteRegistrado(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)
	almacen.meta["https://mcp.notion.com/mcp"] = modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.ejemplo.com/authorize",
		TokenEndpoint:         "https://mcp.ejemplo.com/token",
		ClientID:              "id-de-rous",
	}

	cruda, err := s.AutorizarURL(context.Background(), "dueno", "notion")
	if err != nil {
		t.Fatalf("no pude armar la url: %v", err)
	}
	q, _ := url.Parse(cruda)
	if q.Query().Get("client_id") != "id-de-prueba" {
		t.Errorf("la autorización lleva client_id %q, esperaba el fijo", q.Query().Get("client_id"))
	}
}
