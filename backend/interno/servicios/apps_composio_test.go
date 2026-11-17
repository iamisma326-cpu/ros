package servicios_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// composioFalso es la api de composio en miniatura: lo justo para que el
// servicio recorra el camino real sin salir a internet.
type composioFalso struct {
	mu       sync.Mutex
	llamadas []string
	cuerpos  []map[string]any
	// cuentas es lo que devuelve /connected_accounts
	cuentas []map[string]any
	// authConfigs es lo que devuelve /auth_configs
	authConfigs []map[string]any
	// errorDeClave hace que /toolkits conteste 401
	claveMala bool
	// ejecutar es la respuesta de /tools/execute
	ejecutar string
	// fallaEjecutar devuelve 400 con ese mensaje
	fallaEjecutar string
}

func (c *composioFalso) servidor(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	mux.HandleFunc("/api/v3.1/toolkits", func(w http.ResponseWriter, r *http.Request) {
		c.apunta(r, nil)
		if c.claveMala || r.Header.Get("x-api-key") != "ak_buena" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key"}}`))
			return
		}
		// la api filtra poco: devuelve todos y el cliente comprueba el slug
		_, _ = w.Write([]byte(`{"items":[
			{"slug":"gmail","name":"Gmail","auth_schemes":["OAUTH2"]},
			{"slug":"slack","name":"Slack","auth_schemes":["OAUTH2"]},
			{"slug":"composio_search","name":"Composio Search","auth_schemes":["NO_AUTH"],"no_auth":true}
		]}`))
	})

	mux.HandleFunc("/api/v3.1/connected_accounts", func(w http.ResponseWriter, r *http.Request) {
		c.apunta(r, nil)
		cuerpo, _ := json.Marshal(map[string]any{"items": c.cuentas})
		_, _ = w.Write(cuerpo)
	})

	mux.HandleFunc("/api/v3.1/connected_accounts/link", func(w http.ResponseWriter, r *http.Request) {
		var cuerpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cuerpo)
		c.apunta(r, cuerpo)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"redirect_url":"https://connect.composio.dev/link/lk_1"}`))
	})

	mux.HandleFunc("/api/v3.1/auth_configs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			c.apunta(r, nil)
			cuerpo, _ := json.Marshal(map[string]any{"items": c.authConfigs})
			_, _ = w.Write(cuerpo)
			return
		}
		var cuerpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cuerpo)
		c.apunta(r, cuerpo)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"auth_config":{"id":"ac_nueva"},"toolkit":{"slug":"slack"}}`))
	})

	mux.HandleFunc("/api/v3.1/tools/execute/", func(w http.ResponseWriter, r *http.Request) {
		var cuerpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cuerpo)
		c.apunta(r, cuerpo)
		if c.fallaEjecutar != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"` + c.fallaEjecutar + `"}}`))
			return
		}
		if c.ejecutar == "" {
			c.ejecutar = `{"successful":true,"data":{"ok":true}}`
		}
		_, _ = w.Write([]byte(c.ejecutar))
	})

	mux.HandleFunc("/api/v3.1/tools", func(w http.ResponseWriter, r *http.Request) {
		c.apunta(r, nil)
		toolkit := r.URL.Query().Get("toolkit_slug")
		prefijo := strings.ToUpper(toolkit) + "_"
		_, _ = w.Write([]byte(`{"items":[
			{"slug":"` + prefijo + `ENVIAR_MENSAJE","name":"Enviar mensaje",
			 "description":"manda un mensaje",
			 "input_parameters":{"type":"object","properties":{"texto":{"type":"string"}}}},
			{"slug":"` + prefijo + `LISTAR","name":"Listar","description":"lista cosas"}
		]}`))
	})

	return httptest.NewServer(mux)
}

func (c *composioFalso) apunta(r *http.Request, cuerpo map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.llamadas = append(c.llamadas, r.Method+" "+r.URL.Path)
	c.cuerpos = append(c.cuerpos, cuerpo)
}

func (c *composioFalso) hizo(metodo, ruta string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, l := range c.llamadas {
		if l == metodo+" "+ruta {
			return true
		}
	}
	return false
}

// servicioConComposio arma el servicio contra el composio falso.
func servicioConComposio(t *testing.T, almacen *almacenEnMemoria, falso *composioFalso) *servicios.ServicioApps {
	t.Helper()
	s := servicioDePrueba(t, almacen)
	s.ComposioBase = falso.servidor(t).URL + "/api/v3.1"
	return s
}

// cuentasDePrueba devuelve una cuenta activa de slack y una de gmail a medias.
func cuentasDePrueba() []map[string]any {
	return []map[string]any{
		{"id": "ca_slack", "status": "ACTIVE", "user_id": "ros-dueno",
			"account_email": "yo@ejemplo.com", "toolkit": map[string]any{"slug": "slack"}},
		{"id": "ca_gmail", "status": "ACTIVE", "user_id": "ros-dueno",
			"toolkit": map[string]any{"slug": "gmail"}},
		{"id": "ca_linear", "status": "INITIALIZING", "user_id": "ros-dueno",
			"toolkit": map[string]any{"slug": "linear"}},
	}
}

// TestConectarComposioGuardaUnaAppPorCuentaActiva.
func TestConectarComposioGuardaUnaAppPorCuentaActiva(t *testing.T) {
	almacen := nuevoAlmacen()
	falso := &composioFalso{cuentas: cuentasDePrueba()}
	s := servicioConComposio(t, almacen, falso)

	conexiones, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(conexiones) != 2 {
		t.Fatalf("guarde %d apps, esperaba 2 (la de linear no esta autorizada)", len(conexiones))
	}
	if conexiones[0].Slug != "composio-slack" || conexiones[1].Slug != "composio-gmail" {
		t.Errorf("los slugs son %q y %q", conexiones[0].Slug, conexiones[1].Slug)
	}
	if conexiones[0].Proveedor != modelos.ConexionComposio {
		t.Errorf("el proveedor es %q", conexiones[0].Proveedor)
	}
	if conexiones[0].CuentaID != "ca_slack" {
		t.Errorf("la cuenta es %q", conexiones[0].CuentaID)
	}
	if conexiones[0].CuentaMail != "yo@ejemplo.com" {
		t.Errorf("el correo es %q", conexiones[0].CuentaMail)
	}

	// las herramientas se guardan sin el prefijo del toolkit: el modelo ya sabe
	// en que app esta
	hs := almacen.tools[servicios.ClaveDeToolkit("slack")]
	if len(hs) != 2 {
		t.Fatalf("guardé %d herramientas, esperaba 2", len(hs))
	}
	if hs[0].Nombre != "enviar_mensaje" {
		t.Errorf("la primera herramienta es %q", hs[0].Nombre)
	}
	if len(hs[0].Esquema) == 0 {
		t.Error("la herramienta no tiene esquema")
	}
	if string(hs[1].Esquema) != `{"type":"object","properties":{}}` {
		t.Errorf("el esquema de respaldo es %s", hs[1].Esquema)
	}
}

// TestConectarComposioGuardaLaClaveCifrada.
func TestConectarComposioGuardaLaClaveCifrada(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioConComposio(t, almacen, &composioFalso{cuentas: cuentasDePrueba()})

	conexiones, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", "")
	if err != nil {
		t.Fatal(err)
	}
	if conexiones[0].BovedaID == nil {
		t.Fatal("la conexión no apunta a la bóveda")
	}
	blob, err := almacen.LeerBoveda(context.Background(), *conexiones[0].BovedaID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), "ak_buena") {
		t.Fatal("la clave está en claro en la bóveda")
	}
	claro, err := s.Boveda.Abrir(blob)
	if err != nil {
		t.Fatal(err)
	}
	var tokens servicios.Tokens
	if err := json.Unmarshal(claro, &tokens); err != nil {
		t.Fatal(err)
	}
	if tokens.AccessToken != "ak_buena" {
		t.Errorf("el token guardado es %q", tokens.AccessToken)
	}
}

// TestConectarComposioRechazaLaClaveQueNoEsAka: una clave de consumer (ck_) da
// 401 y el dueño acaba buscando el fallo en ros.
func TestConectarComposioRechazaLaClaveQueNoEsAka(t *testing.T) {
	s := servicioConComposio(t, nuevoAlmacen(), &composioFalso{})

	_, err := s.ConectarComposio(context.Background(), "dueno", "ck_de_consumer", "")
	if err == nil {
		t.Fatal("acepté una clave que no es ak_")
	}
	if !strings.Contains(err.Error(), "ak_") {
		t.Errorf("el error no explica qué clave vale: %v", err)
	}
}

// TestConectarComposioAvisaSiLaClaveNoVale.
func TestConectarComposioAvisaSiLaClaveNoVale(t *testing.T) {
	falso := &composioFalso{claveMala: true}
	s := servicioConComposio(t, nuevoAlmacen(), falso)

	// tiene forma de ak_ pero la api la rechaza
	_, err := s.ConectarComposio(context.Background(), "dueno", "ak_mala", "")
	if err == nil {
		t.Fatal("guardé una clave que la api rechaza")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "clave") {
		t.Errorf("el error no habla de la clave: %v", err)
	}
}

// TestEnlazarComposioDevuelveElEnlace.
func TestEnlazarComposioDevuelveElEnlace(t *testing.T) {
	falso := &composioFalso{}
	s := servicioConComposio(t, nuevoAlmacen(), falso)

	destino, err := s.EnlazarComposio(context.Background(), "dueno", "ak_buena", "slack",
		"https://ros-plum.vercel.app/apps")
	if err != nil {
		t.Fatal(err)
	}
	if destino != "https://connect.composio.dev/link/lk_1" {
		t.Errorf("el enlace es %q", destino)
	}
	if !falso.hizo(http.MethodPost, "/api/v3.1/auth_configs") {
		t.Error("no creó la configuración de auth")
	}
	if !falso.hizo(http.MethodPost, "/api/v3.1/connected_accounts/link") {
		t.Error("no pidió el enlace")
	}
	// el enlace tiene que volver al panel, no dejar al dueño en composio
	ultimo := falso.cuerpos[len(falso.cuerpos)-1]
	if ultimo["callback_url"] != "https://ros-plum.vercel.app/apps" {
		t.Errorf("la vuelta es %v", ultimo["callback_url"])
	}
}

// TestEnlazarComposioReusaLaConfiguracionQueYaExiste.
func TestEnlazarComposioReusaLaConfiguracionQueYaExiste(t *testing.T) {
	falso := &composioFalso{authConfigs: []map[string]any{
		{"id": "ac_de_antes", "toolkit": map[string]any{"slug": "slack"}},
	}}
	s := servicioConComposio(t, nuevoAlmacen(), falso)

	if _, err := s.EnlazarComposio(context.Background(), "dueno", "ak_buena", "slack", ""); err != nil {
		t.Fatal(err)
	}
	if falso.hizo(http.MethodPost, "/api/v3.1/auth_configs") {
		t.Error("creó otra configuración pudiendo reusar la que había")
	}
	ultimo := falso.cuerpos[len(falso.cuerpos)-1]
	if ultimo["auth_config_id"] != "ac_de_antes" {
		t.Errorf("usó la configuración %v", ultimo["auth_config_id"])
	}
}

// TestEjecutarComposioRearmaElSlugYDevuelveLosDatos.
func TestEjecutarComposioRearmaElSlugYDevuelveLosDatos(t *testing.T) {
	falso := &composioFalso{ejecutar: `{"successful":true,"data":{"ts":"123.45"}}`}
	s := servicioConComposio(t, nuevoAlmacen(), falso)

	salida, err := s.EjecutarComposio(context.Background(), "ak_buena", "slack", "ca_slack",
		"enviar_mensaje", map[string]any{"texto": "hola"})
	if err != nil {
		t.Fatal(err)
	}
	// el modelo ve `enviar_mensaje`; composio espera el slug completo
	if !falso.hizo(http.MethodPost, "/api/v3.1/tools/execute/SLACK_ENVIAR_MENSAJE") {
		t.Errorf("llamó a %v", falso.llamadas)
	}
	if salida != `{"ts":"123.45"}` {
		t.Errorf("la salida es %q", salida)
	}
	ultimo := falso.cuerpos[len(falso.cuerpos)-1]
	if ultimo["connected_account_id"] != "ca_slack" {
		t.Errorf("no mandó la cuenta: %v", ultimo["connected_account_id"])
	}
	argumentos, ok := ultimo["arguments"].(map[string]any)
	if !ok || argumentos["texto"] != "hola" {
		t.Errorf("los argumentos son %v", ultimo["arguments"])
	}
}

// TestEjecutarComposioCuentaElErrorDeLaApi: un fallo de composio tiene que
// llegar con su motivo, no como un 500 mudo.
func TestEjecutarComposioCuentaElErrorDeLaApi(t *testing.T) {
	falso := &composioFalso{fallaEjecutar: "No connected account found"}
	s := servicioConComposio(t, nuevoAlmacen(), falso)

	_, err := s.EjecutarComposio(context.Background(), "ak_buena", "slack", "",
		"enviar_mensaje", nil)
	if err == nil {
		t.Fatal("no devolví el error de composio")
	}
	if !strings.Contains(err.Error(), "No connected account found") {
		t.Errorf("el error es %v", err)
	}
}

// TestLlamarAppDeComposioEjecutaPorSuApi.
func TestLlamarAppDeComposioEjecutaPorSuApi(t *testing.T) {
	almacen := nuevoAlmacen()
	falso := &composioFalso{cuentas: cuentasDePrueba(), ejecutar: `{"successful":true,"data":{"ok":1}}`}
	s := servicioConComposio(t, almacen, falso)
	if _, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", ""); err != nil {
		t.Fatal(err)
	}
	a := &servicios.AdaptadorApps{Servicio: s, Almacen: almacen}

	salida, err := a.LlamarApp(context.Background(), "dueno", "composio-slack", "enviar_mensaje",
		map[string]any{"texto": "hola"})
	if err != nil {
		t.Fatal(err)
	}
	if salida != `{"ok":1}` {
		t.Errorf("la salida es %q", salida)
	}
}

// TestLlamarAppDeComposioNoEjecutaLoQueNoSeExpuso.
func TestLlamarAppDeComposioNoEjecutaLoQueNoSeExpuso(t *testing.T) {
	almacen := nuevoAlmacen()
	falso := &composioFalso{cuentas: cuentasDePrueba()}
	s := servicioConComposio(t, almacen, falso)
	if _, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", ""); err != nil {
		t.Fatal(err)
	}
	a := &servicios.AdaptadorApps{Servicio: s, Almacen: almacen}

	_, err := a.LlamarApp(context.Background(), "dueno", "composio-slack", "borrar_todo", nil)
	if err == nil {
		t.Fatal("ejecuté una acción que el toolkit no expone")
	}
	if !strings.Contains(err.Error(), "borrar_todo") {
		t.Errorf("el error es %v", err)
	}
}

// TestListarAppsDelTurnoMuestraLasAppsDeComposio.
func TestListarAppsDelTurnoMuestraLasAppsDeComposio(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioConComposio(t, almacen, &composioFalso{cuentas: cuentasDePrueba()})
	if _, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", ""); err != nil {
		t.Fatal(err)
	}
	a := &servicios.AdaptadorApps{Servicio: s, Almacen: almacen}

	l, err := a.ListarApps(context.Background(), "dueno")
	if err != nil {
		t.Fatal(err)
	}
	if len(l) != 2 {
		t.Fatalf("el turno ve %d apps, esperaba 2", len(l))
	}
	if l[0].Slug != "composio-slack" {
		t.Errorf("el slug es %q", l[0].Slug)
	}
	// el nombre es el del toolkit, no el del slug: "Composio-slack" le dice
	// nada al dueño
	if l[0].Nombre != "Slack" {
		t.Errorf("el nombre es %q", l[0].Nombre)
	}
	if len(l[0].Herramientas) != 2 {
		t.Errorf("el turno ve %d acciones, esperaba 2", len(l[0].Herramientas))
	}
	if l[0].Herramientas[0].Nombre != "enviar_mensaje" {
		t.Errorf("la acción es %q", l[0].Herramientas[0].Nombre)
	}
}

// TestListarIncluyeLasAppsDeComposio: si no salen en el panel, el dueño no
// puede desconectarlas.
func TestListarIncluyeLasAppsDeComposio(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioConComposio(t, almacen, &composioFalso{cuentas: cuentasDePrueba()})
	if _, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", ""); err != nil {
		t.Fatal(err)
	}

	lista, err := s.Listar(context.Background(), "dueno")
	if err != nil {
		t.Fatal(err)
	}
	encontrada := false
	for _, e := range lista {
		if e.App.Slug == "composio-slack" {
			encontrada = true
			if !e.Conectada {
				t.Error("sale como desconectada")
			}
			if e.App.Nombre != "Slack" {
				t.Errorf("el nombre es %q", e.App.Nombre)
			}
		}
	}
	if !encontrada {
		t.Fatal("la app de composio no aparece en la lista")
	}
}

// TestConectarComposioSinNadaAutorizadoNoEsUnFallo: la clave puede ser buena y
// no haber apps todavia; eso se dice con una lista vacia, no con un error.
func TestConectarComposioSinNadaAutorizadoNoEsUnFallo(t *testing.T) {
	s := servicioConComposio(t, nuevoAlmacen(), &composioFalso{})

	conexiones, err := s.ConectarComposio(context.Background(), "dueno", "ak_buena", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(conexiones) != 0 {
		t.Fatalf("guardé %d apps sin nada autorizado", len(conexiones))
	}
}

// TestUnToolkitSinAuthSeConectaSinAutorizarNada.
//
// `composio_search` (21 acciones de búsqueda) no pide cuenta ni clave aparte:
// es la forma de que el agente busque en internet sin registrar nada. el flujo
// de autorizar no sirve aquí porque no hay nada que autorizar.
func TestUnToolkitSinAuthSeConectaSinAutorizarNada(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioConComposio(t, almacen, &composioFalso{})

	conexion, err := s.ConectarComposioSinAuth(context.Background(), "dueno", "ak_buena", "composio_search")
	if err != nil {
		t.Fatal(err)
	}
	if conexion.Slug != "composio-search" {
		t.Errorf("el slug es %q: con el guion bajo se lee composio-composio_search_web", conexion.Slug)
	}
	if conexion.Nombre != "Composio Search" {
		t.Errorf("el nombre es %q", conexion.Nombre)
	}
	if conexion.Proveedor != modelos.ConexionComposio {
		t.Errorf("el proveedor es %q", conexion.Proveedor)
	}

	// las herramientas tienen que quedar guardadas bajo la clave del toolkit
	guardadas, err := almacen.HerramientasDe(context.Background(), servicios.ClaveDeToolkit("composio_search"))
	if err != nil {
		t.Fatal(err)
	}
	if len(guardadas) != 2 {
		t.Fatalf("guardé %d herramientas", len(guardadas))
	}
	if guardadas[0].Nombre != "enviar_mensaje" || guardadas[1].Nombre != "listar" {
		t.Errorf("los nombres son %q y %q", guardadas[0].Nombre, guardadas[1].Nombre)
	}

	// y el turno la ve con su nombre bonito
	adaptador := &servicios.AdaptadorApps{Servicio: s, Almacen: almacen}
	apps, err := adaptador.ListarApps(context.Background(), "dueno")
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0].Nombre != "Composio Search" || len(apps[0].Herramientas) != 2 {
		t.Errorf("el turno ve %+v", apps)
	}
}

// TestUnToolkitConAuthNoSeConectaSinAutorizar: registrarlo daría un botón que
// revienta al pulsarlo.
func TestUnToolkitConAuthNoSeConectaSinAutorizar(t *testing.T) {
	almacen := nuevoAlmacen()
	s := servicioConComposio(t, almacen, &composioFalso{})

	_, err := s.ConectarComposioSinAuth(context.Background(), "dueno", "ak_buena", "slack")
	if err == nil {
		t.Fatal("conectó slack sin autorizar")
	}
	if !strings.Contains(err.Error(), "autorice") {
		t.Errorf("el error es %q", err)
	}
	conexiones, _ := almacen.ConexionesDe(context.Background(), "dueno", "")
	if len(conexiones) != 0 {
		t.Errorf("guardó %d conexiones", len(conexiones))
	}
}

// TestUnToolkitQueComposioNoConoceLoDice.
func TestUnToolkitQueComposioNoConoceLoDice(t *testing.T) {
	s := servicioConComposio(t, nuevoAlmacen(), &composioFalso{})

	_, err := s.ConectarComposioSinAuth(context.Background(), "dueno", "ak_buena", "inventado")
	if err == nil || !strings.Contains(err.Error(), "no conoce la app") {
		t.Fatalf("el error es %v", err)
	}
}
