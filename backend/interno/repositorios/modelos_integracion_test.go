// modelos conectados contra la base real.
//
// lo que un almacen de mentira no puede probar: que el catalogo entre en una
// columna jsonb (un []byte viaja como bytea y postgres lo rechaza, que es
// justo lo que paso en produccion) y que reConectar no duplique la tarjeta.
package repositorios_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

func TestLaConexionDeModeloGuardaSuCatalogo(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `delete from modelo_seleccion where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from modelo_conexiones where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from boveda_entradas where owner_id = $1`, duenoDePrueba)
	})

	bovedaID, err := repo.GuardarEnBoveda(ctx, duenoDePrueba, "modelo:openrouter", []byte{9, 8, 7})
	if err != nil {
		t.Fatalf("no pude guardar en la boveda: %v", err)
	}

	catalogo := []byte(`[{"id":"openai/gpt-4o-mini","name":"GPT-4o mini","efforts":["off"],"images":false,"contextWindow":128000}]`)
	id, err := repo.GuardarConexionDeModelo(ctx, modelos.ConexionDeModelo{
		OwnerID:    duenoDePrueba,
		Provider:   "openrouter",
		Method:     "api_key",
		BaseURL:    "https://openrouter.ai/api/v1",
		ClaveFinal: "1234",
		Modelos:    catalogo,
		BovedaID:   bovedaID,
	})
	if err != nil {
		t.Fatalf("no pude guardar la conexion: %v", err)
	}

	leida, err := repo.ConexionDeModeloPorID(ctx, duenoDePrueba, id)
	if err != nil {
		t.Fatal(err)
	}
	// postgres reordena las claves del jsonb: se compara lo que importa
	var volvio, esperado []map[string]any
	if err := json.Unmarshal(leida.Modelos, &volvio); err != nil {
		t.Fatalf("el catalogo no es json: %v", err)
	}
	if err := json.Unmarshal(catalogo, &esperado); err != nil {
		t.Fatal(err)
	}
	if len(volvio) != 1 || volvio[0]["id"] != esperado[0]["id"] ||
		volvio[0]["name"] != esperado[0]["name"] {
		t.Errorf("el catalogo volvio distinto: %s", leida.Modelos)
	}
	if leida.ClaveFinal != "1234" || leida.BovedaID != bovedaID {
		t.Errorf("la fila volvio incompleta: %+v", leida)
	}
	if leida.UltimoError != "" {
		t.Errorf("la conexion nueva trae error: %q", leida.UltimoError)
	}

	// volver a pegar la clave no puede duplicar la tarjeta
	otraVez, err := repo.GuardarConexionDeModelo(ctx, modelos.ConexionDeModelo{
		OwnerID:    duenoDePrueba,
		Provider:   "openrouter",
		Method:     "api_key",
		BaseURL:    "https://openrouter.ai/api/v1",
		ClaveFinal: "9999",
		Modelos:    []byte(`[]`),
		BovedaID:   bovedaID,
	})
	if err != nil {
		t.Fatalf("no pude reconectar: %v", err)
	}
	if otraVez != id {
		t.Errorf("reconectar creo otra fila: %s y %s", id, otraVez)
	}
	lista, err := repo.ConexionesDeModelo(ctx, duenoDePrueba)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 {
		t.Fatalf("hay %d conexiones despues de reconectar", len(lista))
	}
	if lista[0].ClaveFinal != "9999" {
		t.Errorf("la clave no se actualizo: %q", lista[0].ClaveFinal)
	}

	// el catalogo se puede reescribir y el error se limpia
	if err := repo.MarcarErrorDeModelo(ctx, id, "la clave caduco"); err != nil {
		t.Fatal(err)
	}
	if err := repo.ActualizarModelosDeConexion(ctx, duenoDePrueba, id, []byte(`[{"id":"x"}]`)); err != nil {
		t.Fatal(err)
	}
	leida, err = repo.ConexionDeModeloPorID(ctx, duenoDePrueba, id)
	if err != nil {
		t.Fatal(err)
	}
	if leida.UltimoError != "" {
		t.Errorf("el error viejo sobrevivio: %q", leida.UltimoError)
	}
	var recargado []map[string]any
	if err := json.Unmarshal(leida.Modelos, &recargado); err != nil || len(recargado) != 1 {
		t.Errorf("el catalogo recargado es %s", leida.Modelos)
	}
}

func TestLaSeleccionDeModeloSobreviveYSeBorra(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `delete from modelo_seleccion where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from modelo_conexiones where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from boveda_entradas where owner_id = $1`, duenoDePrueba)
	})

	if _, err := repo.SeleccionDeModelo(ctx, duenoDePrueba); !errors.Is(err, repositorios.ErrSinModelo) {
		t.Fatalf("sin seleccion devolvio %v", err)
	}

	id, err := repo.GuardarConexionDeModelo(ctx, modelos.ConexionDeModelo{
		OwnerID: duenoDePrueba, Provider: "openai", Method: "api_key",
		BaseURL: "https://api.openai.com/v1", Modelos: []byte(`[]`),
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := repo.GuardarSeleccionDeModelo(ctx, duenoDePrueba, modelos.SeleccionDeModelo{
		ConexionID: id, ModeloID: "gpt-4o-mini", Esfuerzo: "off",
	}); err != nil {
		t.Fatal(err)
	}
	elegida, err := repo.SeleccionDeModelo(ctx, duenoDePrueba)
	if err != nil {
		t.Fatal(err)
	}
	if elegida.ConexionID != id || elegida.ModeloID != "gpt-4o-mini" {
		t.Errorf("la seleccion es %+v", elegida)
	}

	// borrar la conexion se lleva la seleccion por delante (on delete cascade)
	if _, err := repo.RevocarConexionDeModelo(ctx, duenoDePrueba, id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SeleccionDeModelo(ctx, duenoDePrueba); !errors.Is(err, repositorios.ErrSinModelo) {
		t.Errorf("la seleccion sobrevivio a la conexion: %v", err)
	}
	if _, err := repo.RevocarConexionDeModelo(ctx, duenoDePrueba, id); !errors.Is(err, repositorios.ErrSinModelo) {
		t.Errorf("revocar dos veces devolvio %v", err)
	}
	if _, err := repo.RevocarConexionDeModelo(ctx, duenoDePrueba, "no-es-uuid"); !errors.Is(err, repositorios.ErrIDNoValido) {
		t.Errorf("un id invalido devolvio %v", err)
	}
}

func TestReconectarNoDejaClavesViejasEnLaBoveda(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `delete from modelo_seleccion where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from modelo_conexiones where owner_id = $1`, duenoDePrueba)
		_, _ = pool.Exec(bg, `delete from boveda_entradas where owner_id = $1`, duenoDePrueba)
	})

	primera, err := repo.GuardarEnBoveda(ctx, duenoDePrueba, "modelo:notion", []byte("clave-vieja"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GuardarConexionDeModelo(ctx, modelos.ConexionDeModelo{
		OwnerID: duenoDePrueba, Provider: "notion", Method: "api_key",
		BaseURL: "https://mcp.notion.com/mcp", Modelos: []byte(`[]`), BovedaID: primera,
	}); err != nil {
		t.Fatal(err)
	}

	segunda, err := repo.GuardarEnBoveda(ctx, duenoDePrueba, "modelo:notion", []byte("clave-nueva"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GuardarConexionDeModelo(ctx, modelos.ConexionDeModelo{
		OwnerID: duenoDePrueba, Provider: "notion", Method: "api_key",
		BaseURL: "https://mcp.notion.com/mcp", Modelos: []byte(`[]`), BovedaID: segunda,
	}); err != nil {
		t.Fatal(err)
	}

	var viejas, nuevas int
	if err := pool.QueryRow(ctx,
		`select count(*) from boveda_entradas where id = $1`, primera).Scan(&viejas); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`select count(*) from boveda_entradas where id = $1`, segunda).Scan(&nuevas); err != nil {
		t.Fatal(err)
	}
	if viejas != 0 {
		t.Error("la clave vieja se quedo en la boveda")
	}
	if nuevas != 1 {
		t.Error("la clave nueva no esta en la boveda")
	}
}
