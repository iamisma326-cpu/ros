package repositorios_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

func TestLaConexionSeGuardaYSeRevoca(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `delete from app_connections where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from boveda_entradas where owner_id = $1`, duenoDePrueba)
	})

	bovedaID, err := repo.GuardarEnBoveda(ctx, duenoDePrueba, "gmail:dueno", []byte{1, 2, 3, 4})
	if err != nil {
		t.Fatalf("no pude guardar en la boveda: %v", err)
	}
	if bovedaID == "" {
		t.Fatal("la boveda no devolvio id")
	}

	guardada, err := repo.GuardarConexion(ctx, modelos.Conexion{
		OwnerID: duenoDePrueba, Slug: "gmail", CuentaID: "cuenta-1",
		CuentaMail: "dueno@ejemplo.com", Proveedor: modelos.ConexionMCP,
		BovedaID: &bovedaID, Scopes: []string{"gmail.readonly"},
	})
	if err != nil {
		t.Fatalf("no pude guardar la conexion: %v", err)
	}
	if guardada.ID == "" {
		t.Fatal("la conexion no tiene id")
	}
	if guardada.Proveedor != "mcp" {
		t.Errorf("el proveedor es %q, esperaba mcp", guardada.Proveedor)
	}

	otraVez, err := repo.GuardarConexion(ctx, modelos.Conexion{
		OwnerID: duenoDePrueba, Slug: "gmail", CuentaID: "cuenta-1",
		CuentaMail: "dueno@ejemplo.com", Proveedor: modelos.ConexionMCP,
		BovedaID: &bovedaID, Scopes: []string{"gmail.readonly", "gmail.send"},
	})
	if err != nil {
		t.Fatalf("reconectar fallo: %v", err)
	}
	if otraVez.ID != guardada.ID {
		t.Errorf("reconectar creo otra fila: %s != %s", otraVez.ID, guardada.ID)
	}

	vivas, err := repo.ConexionesDe(ctx, duenoDePrueba, "gmail")
	if err != nil {
		t.Fatal(err)
	}
	if len(vivas) != 1 {
		t.Fatalf("hay %d conexiones vivas de gmail, esperaba 1", len(vivas))
	}
	if len(vivas[0].Scopes) != 2 {
		t.Errorf("los scopes no se actualizaron: %v", vivas[0].Scopes)
	}

	idBoveda, err := repo.RevocarConexion(ctx, duenoDePrueba, "gmail")
	if err != nil {
		t.Fatalf("revocar fallo: %v", err)
	}
	if idBoveda != bovedaID {
		t.Errorf("revocar devolvio boveda %q, esperaba %q", idBoveda, bovedaID)
	}

	vivas, _ = repo.ConexionesDe(ctx, duenoDePrueba, "gmail")
	if len(vivas) != 0 {
		t.Errorf("tras revocar quedan %d conexiones vivas", len(vivas))
	}

	if _, err := repo.RevocarConexion(ctx, duenoDePrueba, "gmail"); err == nil {
		t.Error("revocar dos veces no devolvio error")
	}
}

func TestDesconectarPorIDEsIdempotente(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `delete from app_connections where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from boveda_entradas where owner_id = $1`, duenoDePrueba)
	})

	bovedaID, err := repo.GuardarEnBoveda(ctx, duenoDePrueba, "sheets:dueno", []byte{1, 2, 3})
	if err != nil {
		t.Fatalf("no pude guardar en la boveda: %v", err)
	}
	guardada, err := repo.GuardarConexion(ctx, modelos.Conexion{
		OwnerID: duenoDePrueba, Slug: "googlesheets", Proveedor: modelos.ConexionDirecto,
		BovedaID: &bovedaID, Scopes: []string{"spreadsheets"},
	})
	if err != nil {
		t.Fatalf("no pude guardar la conexion: %v", err)
	}

	idBoveda, err := repo.RevocarConexionPorID(ctx, duenoDePrueba, guardada.ID)
	if err != nil {
		t.Fatalf("la primera desconexion fallo: %v", err)
	}
	if idBoveda != bovedaID {
		t.Errorf("devolvio boveda %q, esperaba %q", idBoveda, bovedaID)
	}

	if _, err := repo.RevocarConexionPorID(ctx, duenoDePrueba, guardada.ID); !errors.Is(err, repositorios.ErrSinConexion) {
		t.Errorf("la segunda desconexion devolvio %v, esperaba ErrSinConexion", err)
	}

	if _, err := repo.RevocarConexionPorID(ctx, duenoDePrueba, "no-es-un-uuid"); !errors.Is(err, repositorios.ErrIDNoValido) {
		t.Errorf("un id invalido devolvio %v, esperaba ErrIDNoValido", err)
	}
}

func TestElStateSeGastaUnaSolaVez(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from app_oauth_estados where owner_id = $1`, duenoDePrueba)
	})

	state := "state-de-prueba-000000000000000001"
	err := repo.CrearEstado(ctx, modelos.EstadoOAuth{
		State: state, OwnerID: duenoDePrueba, Slug: "gmail",
		RedirectURI: "https://ejemplo.com/callback",
		Verificador: "verificador-pkce",
		ExpiraEn:    time.Now().Add(15 * time.Minute),
	})
	if err != nil {
		t.Fatalf("no pude crear el state: %v", err)
	}

	e, err := repo.ConsumirEstado(ctx, state)
	if err != nil {
		t.Fatalf("el state valido no se acepto: %v", err)
	}
	if e.Verificador != "verificador-pkce" {
		t.Errorf("no volvio el verificador pkce: %q", e.Verificador)
	}
	if e.Slug != "gmail" {
		t.Errorf("el slug es %q", e.Slug)
	}

	if _, err := repo.ConsumirEstado(ctx, state); !errors.Is(err, repositorios.ErrStateInvalido) {
		t.Errorf("el state se canjeo dos veces: %v", err)
	}
}

func TestUnStateVencidoNoVale(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from app_oauth_estados where owner_id = $1`, duenoDePrueba)
	})

	state := "state-vencido-00000000000000000002"
	if err := repo.CrearEstado(ctx, modelos.EstadoOAuth{
		State: state, OwnerID: duenoDePrueba, Slug: "gmail",
		RedirectURI: "https://ejemplo.com/callback",
		ExpiraEn:    time.Now().Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.ConsumirEstado(ctx, state); !errors.Is(err, repositorios.ErrStateInvalido) {
		t.Errorf("un state vencido se acepto: %v", err)
	}
}

func TestUnStateQueNoExisteNoVale(t *testing.T) {
	repo := repositorios.NuevoRepoAgente(abrirPool(t))

	_, err := repo.ConsumirEstado(context.Background(), "inventado")
	if !errors.Is(err, repositorios.ErrStateInvalido) {
		t.Errorf("un state inventado devolvio %v", err)
	}
}

func TestLasHerramientasSeReemplazan(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	uri := "https://mcp.prueba.test/mcp"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from app_tools where redirect_uri = $1`, uri)
	})

	primeras := []modelos.HerramientaDescubierta{
		{RedirectURI: uri, Nombre: "buscar", Descripcion: "busca", Esquema: []byte(`{"type":"object"}`)},
		{RedirectURI: uri, Nombre: "enviar", Descripcion: "envia", Esquema: []byte(`{"type":"object"}`)},
	}
	if err := repo.GuardarHerramientas(ctx, uri, primeras); err != nil {
		t.Fatal(err)
	}

	traidas, err := repo.HerramientasDe(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	if len(traidas) != 2 {
		t.Fatalf("hay %d herramientas, esperaba 2", len(traidas))
	}

	segundas := []modelos.HerramientaDescubierta{
		{RedirectURI: uri, Nombre: "buscar", Descripcion: "busca v2", Esquema: []byte(`{"type":"object"}`)},
		{RedirectURI: uri, Nombre: "borrar", Descripcion: "borra", Esquema: []byte(`{"type":"object"}`)},
	}
	if err := repo.GuardarHerramientas(ctx, uri, segundas); err != nil {
		t.Fatal(err)
	}

	traidas, _ = repo.HerramientasDe(ctx, uri)
	if len(traidas) != 2 {
		t.Fatalf("tras refrescar hay %d herramientas, esperaba 2", len(traidas))
	}
	nombres := map[string]string{}
	for _, h := range traidas {
		nombres[h.Nombre] = h.Descripcion
	}
	if _, sigue := nombres["enviar"]; sigue {
		t.Error("la herramienta que el servidor ya no expone sigue en la base")
	}
	if nombres["buscar"] != "busca v2" {
		t.Errorf("la descripcion no se actualizo: %q", nombres["buscar"])
	}
}

func TestElEventoSeGuardaUnaVez(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from app_eventos where owner_id = $1`, duenoDePrueba)
	})

	e := modelos.EventoApp{
		ID: "evento-1", OwnerID: duenoDePrueba, Slug: "gmail",
		Resumen: "correo nuevo", Datos: []byte(`{"de":"alguien"}`),
	}

	nuevo, err := repo.GuardarEvento(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	if !nuevo {
		t.Error("el primer evento deberia ser nuevo")
	}

	nuevo, err = repo.GuardarEvento(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	if nuevo {
		t.Error("el evento repetido no deberia ser nuevo")
	}

	pendientes, err := repo.EventosPendientes(ctx, duenoDePrueba, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pendientes) != 1 {
		t.Fatalf("hay %d eventos pendientes, esperaba 1", len(pendientes))
	}

	if tomo, _ := repo.TomarEvento(ctx, "evento-1"); !tomo {
		t.Error("el primero en tomarlo deberia poder")
	}
	if tomo, _ := repo.TomarEvento(ctx, "evento-1"); tomo {
		t.Error("dos procesos tomaron el mismo evento")
	}
}

func TestLaMetadataOAuthSeGuardaYSeRefresca(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	endpoint := "https://mcp.meta.test/mcp"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from app_oauth_meta where endpoint = $1`, endpoint)
	})

	primera := modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.meta.test/v1/authorize",
		TokenEndpoint:         "https://mcp.meta.test/v1/token",
		ScopesSupported:       []string{"read"},
	}
	if err := repo.GuardarMetadataOAuth(ctx, endpoint, primera); err != nil {
		t.Fatal(err)
	}

	traida, err := repo.MetadataOAuthDe(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if traida.AuthorizationEndpoint != primera.AuthorizationEndpoint {
		t.Errorf("el endpoint es %q", traida.AuthorizationEndpoint)
	}
	if len(traida.ScopesSupported) != 1 || traida.ScopesSupported[0] != "read" {
		t.Errorf("los scopes son %v", traida.ScopesSupported)
	}

	segunda := modelos.MetadataOAuth{
		AuthorizationEndpoint: "https://mcp.meta.test/v2/authorize",
		TokenEndpoint:         "https://mcp.meta.test/v2/token",
		ScopesSupported:       []string{"read", "write"},
	}
	if err := repo.GuardarMetadataOAuth(ctx, endpoint, segunda); err != nil {
		t.Fatal(err)
	}

	traida, _ = repo.MetadataOAuthDe(ctx, endpoint)
	if traida.AuthorizationEndpoint != segunda.AuthorizationEndpoint {
		t.Errorf("no se refresco: %q", traida.AuthorizationEndpoint)
	}

	var n int
	_ = pool.QueryRow(ctx, `select count(*) from app_oauth_meta where endpoint = $1`, endpoint).Scan(&n)
	if n != 1 {
		t.Errorf("hay %d filas de metadata para el mismo endpoint", n)
	}

	if _, err := repo.MetadataOAuthDe(ctx, "https://no.existe/mcp"); err == nil {
		t.Error("una metadata inexistente no devolvio error")
	}
}
