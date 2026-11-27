package servicios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Una campaña con plantilla se valida antes de salir. Si la plantilla no cubre
// sus huecos, el fallo tiene que aparecer al crearla y no en el mensaje 300.
func TestLaCampaniaConPlantillaSeValidaAlCrear(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	dueno := "dueno-campania-plantilla"
	repoPlantillas := repositorios.NuevoRepoPlantillas(pool)
	plantillas := servicios.NuevoServicioPlantillas(repoPlantillas, dueno)

	plantilla, err := plantillas.Crear(ctx,
		"promo_"+timeSufijo(), "Hola {{1}}, tu pedido {{2}} va en camino.", "UTILITY", "aprobada")
	if err != nil {
		t.Fatalf("no pude crear la plantilla: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `delete from envios where owner_id = $1`, dueno)
		_, _ = pool.Exec(c, `delete from mensaje_plantillas where nombre = $1`, plantilla.Nombre)
	})

	campanias := servicios.NuevoServicioCampanias(repositorios.NuevoRepoVentas(pool), dueno, "America/Lima")
	campanias.Plantillas = plantillas

	// con todas las variables: se crea
	creada, err := campanias.Crear(ctx, servicios.NuevaCampania{
		Nombre:        "Promo con plantilla " + timeSufijo(),
		Plantilla:     "Hola, te escribimos por tu pedido.",
		PorMinuto:     6,
		PlantillaWAID: plantilla.ID,
		VariablesWA:   []string{"Ana", "A-123"},
	})
	if err != nil {
		t.Fatalf("la campaña con la plantilla completa tenía que crearse: %v", err)
	}
	if creada.PlantillaWAID == nil || *creada.PlantillaWAID != plantilla.ID {
		t.Errorf("la campaña no quedó ligada a la plantilla: %+v", creada.PlantillaWAID)
	}
	if creada.PlantillaWANombre != plantilla.Nombre {
		t.Errorf("el nombre de la plantilla quedó %q", creada.PlantillaWANombre)
	}

	// sin las variables: falla al crear, no al enviar
	_, err = campanias.Crear(ctx, servicios.NuevaCampania{
		Nombre:        "Promo incompleta " + timeSufijo(),
		Plantilla:     "Hola.",
		PorMinuto:     6,
		PlantillaWAID: plantilla.ID,
		VariablesWA:   []string{"Ana"},
	})
	if err == nil {
		t.Fatal("una plantilla a la que le falta una variable no puede salir")
	}

	// una plantilla que no existe: falla
	_, err = campanias.Crear(ctx, servicios.NuevaCampania{
		Nombre:        "Promo fantasma " + timeSufijo(),
		Plantilla:     "Hola.",
		PorMinuto:     6,
		PlantillaWAID: 999999,
	})
	if err == nil {
		t.Fatal("una plantilla inexistente no puede pasar")
	}
}

func timeSufijo() string {
	return time.Now().Format("150405.000000")
}
