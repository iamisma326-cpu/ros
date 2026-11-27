package repositorios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
)

// La analítica tiene que devolver un día por cada día pedido, incluso los
// vacíos: una serie que se salta los días en cero dibuja una gráfica que
// sugiere actividad donde no la hubo.

func TestElResumenDevuelveUnDiaPorCadaDiaPedido(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAnalitica(pool)

	resumen, err := repo.Resumen(ctx, "dueno-analitica", "America/Lima", 14)
	if err != nil {
		t.Fatalf("no pude leer el resumen: %v", err)
	}
	if len(resumen.Dias) != 14 {
		t.Fatalf("pedí 14 días y vinieron %d", len(resumen.Dias))
	}

	// los días vienen en orden y el último es hoy en la zona del dueño
	anterior := ""
	for _, dia := range resumen.Dias {
		if anterior != "" && dia.Dia <= anterior {
			t.Fatalf("los días tienen que ir en orden: %q después de %q", dia.Dia, anterior)
		}
		anterior = dia.Dia
	}
	hoy := time.Now().In(mustZona(t, "America/Lima")).Format("2006-01-02")
	if resumen.Dias[len(resumen.Dias)-1].Dia != hoy {
		t.Errorf("el último día es %q, esperaba hoy (%q)",
			resumen.Dias[len(resumen.Dias)-1].Dia, hoy)
	}

	// un pedido absurdo no rompe nada: se acota a 90
	if grande, err := repo.Resumen(ctx, "dueno-analitica", "America/Lima", 5000); err != nil {
		t.Fatalf("un pedido grande no debería fallar: %v", err)
	} else if len(grande.Dias) != 90 {
		t.Errorf("pedí 5000 días y vinieron %d, esperaba el tope de 90", len(grande.Dias))
	}
}

func mustZona(t *testing.T, nombre string) *time.Location {
	t.Helper()
	lugar, err := time.LoadLocation(nombre)
	if err != nil {
		t.Fatalf("no pude cargar la zona %s: %v", nombre, err)
	}
	return lugar
}
