package repositorios_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// La prueba del panel se guarda como un turno más, para poder comparar dos
// versiones del mismo agente. Lo que este test fija es lo otro: que esa
// prueba NO cuente como gasto. Si contara, probar un prompt subiría el tope
// diario, la pantalla de consumo y el historial de Trust sin que ningún
// cliente haya escrito.

func TestLaPruebaDelPanelNoCuentaComoGasto(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	owner := "prueba-gasto-" + uuid.NewString()

	agentes := repositorios.NuevoRepoAgentes(pool)
	turnos := repositorios.NuevoRepoAgente(pool)

	agente, err := agentes.Crear(ctx, modelos.Agente{
		OwnerID: owner, Nombre: "Agente de prueba", Estado: modelos.AgenteActivo,
	})
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from agentes where owner_id = $1`, owner)
		_, _ = pool.Exec(context.Background(), `delete from hilos where owner_id = $1`, owner)
	})

	hilo, err := agentes.HiloDePrueba(ctx, owner, agente.ID)
	if err != nil {
		t.Fatalf("no pude preparar el hilo de prueba: %v", err)
	}
	if hilo.Canal != "prueba" {
		t.Errorf("el hilo de prueba quedó en el canal %q", hilo.Canal)
	}

	const coste = 5.0
	id, err := agentes.GuardarTurnoDePrueba(ctx, owner, hilo.ID, modelos.TurnoDePrueba{
		AgenteID:      agente.ID,
		VersionNumero: 1,
		Instruccion:   "hola",
		Respuesta:     "hola, ¿en qué te ayudo?",
		TokensEntrada: 100,
		TokensSalida:  20,
		CosteUSD:      coste,
		LatenciaMs:    120,
		Herramientas:  []string{"buscar"},
		Eventos: []modelos.EventoTurno{
			{Tipo: "herramienta", Herramienta: "buscar", Contenido: "consulta"},
		},
	})
	if err != nil {
		t.Fatalf("no pude guardar la prueba: %v", err)
	}
	if id == 0 {
		t.Fatal("la prueba se guardó sin id")
	}

	// el gasto del día tiene que seguir en cero
	gastado, err := turnos.GastoDeHoy(ctx, owner, "America/Lima")
	if err != nil {
		t.Fatalf("no pude leer el gasto: %v", err)
	}
	if gastado != 0 {
		t.Fatalf("la prueba contó como gasto: %.4f", gastado)
	}

	desglose, err := turnos.GastoDesglosado(ctx, owner, "America/Lima")
	if err != nil {
		t.Fatalf("no pude leer el desglose: %v", err)
	}
	if desglose.Turnos != 0 || desglose.CosteUSD != 0 {
		t.Fatalf("el desglose contó la prueba: %+v", desglose)
	}

	// y el consumo del agente tampoco
	consumo, err := agentes.Consumo(ctx, agente.ID,
		time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("no pude leer el consumo: %v", err)
	}
	if consumo.Turnos != 0 || consumo.CosteUSD != 0 {
		t.Fatalf("el consumo del agente contó la prueba: %+v", consumo)
	}

	// pero la prueba SÍ aparece en los runs: para eso se guarda
	runs, err := agentes.Runs(ctx, agente.ID, 10)
	if err != nil {
		t.Fatalf("no pude leer los runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("esperaba un run y hay %d", len(runs))
	}
	if runs[0].Origen != "prueba" {
		t.Errorf("el run quedó con origen %q, debería ser «prueba»", runs[0].Origen)
	}
	if runs[0].Respuesta != "hola, ¿en qué te ayudo?" {
		t.Errorf("el run no guardó la respuesta: %q", runs[0].Respuesta)
	}
}
