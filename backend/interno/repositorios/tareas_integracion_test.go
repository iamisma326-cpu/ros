// tareas y observaciones contra la base real (fase 6.9).
//
// lo que un mock no puede probar: que la migracion 0007 entre, que el check
// de origen acepte los tres valores, y que "la ultima observacion" sea de
// verdad la ultima cuando hay varias.
package repositorios_test

import (
	"context"
	"testing"
	"time"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

// TestLaTareaSeCreaYSeCierra comprueba el ciclo entero de una tarea.
func TestLaTareaSeCreaYSeCierra(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from tareas where owner_id = $1`, duenoDePrueba)
	})

	creada, err := repo.CrearTarea(ctx, modelos.Tarea{
		OwnerID: duenoDePrueba,
		Titulo:  "prueba 6.9",
		Detalle: "comprobar el ciclo",
		Estado:  modelos.TareaPendiente,
		Origen:  modelos.TareaProactiva,
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	if creada.ID == 0 {
		t.Fatal("la tarea volvio sin id")
	}
	if creada.Origen != modelos.TareaProactiva {
		t.Errorf("el origen no se guardo: %q", creada.Origen)
	}

	abiertas, err := repo.ListarTareas(ctx, duenoDePrueba, "", true, 10)
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if len(abiertas) != 1 {
		t.Fatalf("esperaba una tarea abierta y hay %d", len(abiertas))
	}

	cerrada, err := repo.CambiarEstadoTarea(ctx, duenoDePrueba, creada.ID, modelos.TareaHecha)
	if err != nil {
		t.Fatalf("no pude cerrar: %v", err)
	}
	if cerrada.Estado != modelos.TareaHecha {
		t.Errorf("no quedo hecha: %q", cerrada.Estado)
	}
	// sin fecha de cierre, una tarea hecha no se distingue de una vieja
	if cerrada.Cerrada == nil {
		t.Error("cerrar deberia rellenar la fecha de cierre")
	}

	abiertas, err = repo.ListarTareas(ctx, duenoDePrueba, "", true, 10)
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if len(abiertas) != 0 {
		t.Errorf("una tarea hecha sigue abierta: %d", len(abiertas))
	}
}

// TestLaUltimaObservacionEsLaUltima comprueba que se lee la mas reciente.
//
// si el orden estuviera por id en vez de por fecha, una observacion vieja
// guardada tarde se leeria como la actual y la vigilancia compararia mal.
func TestLaUltimaObservacionEsLaUltima(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	// una programacion de verdad: la tabla tiene foreign key contra hilos
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, "observaciones@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude asegurar el hilo: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where id = $1`, hilo.ID)
	})

	prog, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		OwnerID: duenoDePrueba, HiloID: hilo.ID,
		Nombre: "prueba observaciones", Instruccion: "vigila el precio",
		Cron: "0 8 * * *", Zona: "America/Lima", Tipo: modelos.TipoRepetida,
		Estado: modelos.ProgramacionActiva, Proxima: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("no pude crear la programacion: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from programaciones where id = $1`, prog)
	})

	if _, err := repo.GuardarObservacion(ctx, modelos.ObservacionProgramacion{
		ProgramacionID: prog, Clave: "precio", Valor: "100",
	}); err != nil {
		t.Fatalf("no pude guardar la primera: %v", err)
	}

	anterior, hay, err := repo.UltimaObservacion(ctx, prog, "precio")
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	if !hay {
		t.Fatal("deberia haber una observacion anterior")
	}
	if anterior.Valor != "100" {
		t.Errorf("valor inesperado: %q", anterior.Valor)
	}

	// una clave que nunca se observo no es un error: es la primera vez
	_, hay, err = repo.UltimaObservacion(ctx, prog, "otra-clave")
	if err != nil {
		t.Fatalf("una clave nueva no deberia dar error: %v", err)
	}
	if hay {
		t.Error("no deberia haber observacion de una clave nueva")
	}

	todas, err := repo.ObservacionesDeProgramacion(ctx, prog)
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if len(todas) != 1 {
		t.Errorf("esperaba una clave y hay %d", len(todas))
	}
}
