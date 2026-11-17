package servicios_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// adaptadorDePrueba arma el adaptador con almacen en memoria.
func adaptadorDePrueba(t *testing.T, almacen *almacenEnMemoria) (*servicios.AdaptadorApps, *servicios.ServicioApps) {
	t.Helper()
	s := servicioDePrueba(t, almacen)
	return &servicios.AdaptadorApps{Servicio: s, Almacen: almacen}, s
}

// conectarDeja lista la conexión con sus tokens cifrados.
func conectarDeja(t *testing.T, almacen *almacenEnMemoria, s *servicios.ServicioApps, slug string, tokens servicios.Tokens) modelos.Conexion {
	t.Helper()
	app, _ := servicios.AppPorSlug(slug)

	claro, _ := json.Marshal(tokens)
	blob, err := s.Boveda.Sellar(claro)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := almacen.GuardarEnBoveda(context.Background(), "dueno", slug, blob)

	c := modelos.Conexion{
		OwnerID: "dueno", Slug: slug, BovedaID: &id,
		CuentaMail: "yo@ejemplo.com",
	}
	almacen.conexiones = append(almacen.conexiones, c)

	// las herramientas que el servidor expuso al conectar
	almacen.tools[app.Endpoint] = []modelos.HerramientaDescubierta{
		{RedirectURI: app.Endpoint, Nombre: "leer"},
	}
	return c
}

// TestListarAppsDelTurnoTraeLoConectado.
func TestListarAppsDelTurnoTraeLoConectado(t *testing.T) {
	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)
	conectarDeja(t, almacen, s, "googlesheets", servicios.Tokens{AccessToken: "tk"})

	l, err := a.ListarApps(context.Background(), "dueno")
	if err != nil {
		t.Fatal(err)
	}
	if len(l) != 1 {
		t.Fatalf("listo %d apps, esperaba 1", len(l))
	}
	if l[0].Slug != "googlesheets" {
		t.Errorf("el slug es %q", l[0].Slug)
	}
	if l[0].Cuenta != "yo@ejemplo.com" {
		t.Errorf("la cuenta es %q", l[0].Cuenta)
	}
	// una app directa no publica `tools/list`: sus acciones vienen del codigo,
	// y tienen que llegar al agente igual que las de un mcp
	if len(l[0].Herramientas) != 5 {
		t.Fatalf("esperaba 5 acciones de sheets, hay %d", len(l[0].Herramientas))
	}
	nombres := map[string]bool{}
	for _, h := range l[0].Herramientas {
		nombres[h.Nombre] = true
		if len(h.Esquema) == 0 {
			t.Errorf("la accion %q no tiene esquema", h.Nombre)
		}
	}
	for _, esperada := range []string{"leer_rango", "escribir_rango", "anadir_filas", "listar_hojas", "crear_hoja"} {
		if !nombres[esperada] {
			t.Errorf("falta la accion %q", esperada)
		}
	}
}

// TestLlamarAppUsaElTokenDescifrado.
func TestLlamarAppUsaElTokenDescifrado(t *testing.T) {
	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)

	var visto string
	llamador := &clienteDeMentira{fn: func(token, nombre string) (string, error) {
		visto = token
		return "ok", nil
	}}
	mcp, endpoint := llamador.cliente(t)
	a.MCP = mcp
	// se redirige la app ANTES de conectarla: conectarDeja guarda sus
	// herramientas bajo el endpoint que la app tenga en ese momento
	// una app mcp: las directas de google no pasan por el cliente mcp, tienen
	// sus acciones en el catalogo
	sustituirEndpoint(t, "notion", endpoint)
	conectarDeja(t, almacen, s, "notion", servicios.Tokens{AccessToken: "tk-bueno"})

	if _, err := a.LlamarApp(context.Background(), "dueno", "notion", "leer", nil); err != nil {
		t.Fatalf("no pude llamar: %v", err)
	}
	if visto != "tk-bueno" {
		t.Errorf("uso el token %q", visto)
	}
}

// TestLlamarAppRechazaUnaAccionQueElServidorNoExpuso es lo que impide que el
// modelo invente acciones.
func TestLlamarAppRechazaUnaAccionQueElServidorNoExpuso(t *testing.T) {
	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)
	conectarDeja(t, almacen, s, "googlesheets", servicios.Tokens{AccessToken: "tk"})

	llamador := &clienteDeMentira{fn: func(token, nombre string) (string, error) {
		t.Error("salio una llamada que no debio hacerse")
		return "", nil
	}}
	mcp, endpoint := llamador.cliente(t)
	a.MCP = mcp
	sustituirEndpoint(t, "googlesheets", endpoint)

	_, err := a.LlamarApp(context.Background(), "dueno", "googlesheets", "borrar_todo", nil)
	if err == nil {
		t.Fatal("acepto una accion que el servidor no expone")
	}
	if !strings.Contains(err.Error(), "no tiene la acción") {
		t.Errorf("el error es %v", err)
	}
}

// TestLlamarUnaAppQueNoEstaConectada.
func TestLlamarUnaAppQueNoEstaConectada(t *testing.T) {
	a, _ := adaptadorDePrueba(t, nuevoAlmacen())

	if _, err := a.LlamarApp(context.Background(), "dueno", "gmail", "leer", nil); err == nil {
		t.Fatal("llamo a una app que no esta conectada")
	}
}

// TestLlamarUnaAppQueNoExisteEnElCatalogo.
func TestLlamarUnaAppQueNoExisteEnElCatalogo(t *testing.T) {
	a, _ := adaptadorDePrueba(t, nuevoAlmacen())

	if _, err := a.LlamarApp(context.Background(), "dueno", "inventada", "leer", nil); err == nil {
		t.Fatal("llamo a una app del catalogo inexistente")
	}
}

// TestRenovarElTokenVencidoAntesDeLlamar.
//
// el access token de google dura una hora: sin renovar, la integracion
// "deja de funcionar" y el dueño no entiende por que.
func TestRenovarElTokenVencidoAntesDeLlamar(t *testing.T) {
	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)

	// un servidor que hace de proveedor oauth Y de servidor mcp
	renovaciones := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "refresh_token" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			renovaciones++
			_, _ = w.Write([]byte(`{"access_token":"tk-nuevo","expires_in":3600}`))
			return
		}
		// json-rpc: la llamada a la herramienta
		var peticion struct {
			ID int64 `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&peticion)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": peticion.ID,
			"result": map[string]any{"content": []map[string]any{
				{"type": "text", "text": "con " + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")},
			}},
		})
	}))
	defer srv.Close()

	// el mismo cliente http para el canje y para mcp
	s.HTTP = srv.Client()
	s.PermitirEndpointPrivado = true
	a.MCP = &servicios.ClienteMCP{HTTP: srv.Client(), PermitirEndpointPrivado: true}

	original := servicios.Catalogo
	servicios.Catalogo = append([]servicios.App{{
		Slug: "prueba", Nombre: "Prueba", Transporte: servicios.TransporteMCP,
		Endpoint: srv.URL, Autorizar: srv.URL + "/auth", Token: srv.URL + "/token",
	}}, servicios.Catalogo...)
	t.Cleanup(func() { servicios.Catalogo = original })

	// vencido hace un rato, con refresh token
	conectarDeja(t, almacen, s, "prueba", servicios.Tokens{
		AccessToken:  "tk-viejo",
		RefreshToken: "refresco",
		ExpiraEn:     time.Now().Add(-time.Hour),
	})

	salida, err := a.LlamarApp(context.Background(), "dueno", "prueba", "leer", nil)
	if err != nil {
		t.Fatalf("no pude llamar: %v", err)
	}
	if renovaciones != 1 {
		t.Errorf("renovo %d veces, esperaba 1", renovaciones)
	}
	if !strings.Contains(salida, "tk-nuevo") {
		t.Errorf("uso el token viejo: %q", salida)
	}
}

// TestUnTokenVencidoSinRefreshPideReconectar.
func TestUnTokenVencidoSinRefreshPideReconectar(t *testing.T) {
	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)
	conectarDeja(t, almacen, s, "googlesheets", servicios.Tokens{
		AccessToken: "tk", ExpiraEn: time.Now().Add(-time.Hour),
	})

	mcp, endpoint := (&clienteDeMentira{fn: func(string, string) (string, error) { return "", nil }}).cliente(t)
	a.MCP = mcp
	sustituirEndpoint(t, "googlesheets", endpoint)

	_, err := a.LlamarApp(context.Background(), "dueno", "googlesheets", "leer", nil)
	if err == nil {
		t.Fatal("llamo con un token vencido sin poder renovar")
	}
	if !strings.Contains(err.Error(), "reconectar") {
		t.Errorf("el error no dice que hacer: %v", err)
	}
}

// clienteDeMentira simula el servidor mcp.
type clienteDeMentira struct {
	fn func(token, nombre string) (string, error)
}

// cliente devuelve el cliente mcp y el endpoint del servidor simulado.
func (c *clienteDeMentira) cliente(t *testing.T) (*servicios.ClienteMCP, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var peticion struct {
			ID     int64 `json:"id"`
			Params struct {
				Nombre string `json:"name"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&peticion)

		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		texto, err := c.fn(token, peticion.Params.Nombre)

		cuerpo := map[string]any{
			"jsonrpc": "2.0", "id": peticion.ID,
			"result": map[string]any{
				"content": []map[string]any{{"type": "text", "text": texto}},
			},
		}
		if err != nil {
			cuerpo["error"] = map[string]any{"code": -32000, "message": err.Error()}
		}
		_ = json.NewEncoder(w).Encode(cuerpo)
	}))
	t.Cleanup(srv.Close)

	return &servicios.ClienteMCP{HTTP: srv.Client(), PermitirEndpointPrivado: true}, srv.URL
}

// sustituirEndpoint apunta una app del catalogo al servidor simulado.
func sustituirEndpoint(t *testing.T, slug, endpoint string) {
	t.Helper()
	original := servicios.Catalogo
	nuevo := make([]servicios.App, 0, len(original))
	for _, a := range original {
		if a.Slug == slug {
			a.Endpoint = endpoint
		}
		nuevo = append(nuevo, a)
	}
	servicios.Catalogo = nuevo
	t.Cleanup(func() { servicios.Catalogo = original })
}
