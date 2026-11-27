package repositorios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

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

func TestLaUltimaObservacionEsLaUltima(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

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

// Los filtros de la agenda: por negocio y por vencimiento. Son los que
// allowing decidir «qué vence hoy» y «de qué cliente es», sin leer la lista
// entera.
func TestLosFiltrosDeLaAgendaFiltranPorNegocioYVencimiento(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from tareas where owner_id = $1`, duenoDePrueba)
	})

	ayer := time.Now().Add(-48 * time.Hour)
	// El mediodía de hoy y no «dentro de tres horas»: pasadas las 21:00, sumar
	// tres horas cae en el día siguiente y la tarea de «hoy» deja de serlo. El
	// test dependía de la hora a la que se corriera.
	ahora := time.Now()
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 12, 0, 0, 0, ahora.Location())
	manana := time.Now().Add(30 * time.Hour)

	crear := func(titulo string, negocio *int64, vence *time.Time) {
		t.Helper()
		if _, err := repo.CrearTarea(ctx, modelos.Tarea{
			OwnerID:   duenoDePrueba,
			Titulo:    titulo,
			Estado:    modelos.TareaPendiente,
			Origen:    modelos.TareaManual,
			NegocioID: negocio,
			Vence:     vence,
		}); err != nil {
			t.Fatalf("no pude crear %q: %v", titulo, err)
		}
	}
	// Un negocio de verdad: las tareas apuntan a uno con llave foranea. El
	// embudo por defecto se siembra si no existe.
	repoVentas := repositorios.NuevoRepoVentas(pool)
	if _, err := repoVentas.Sembrar(ctx, duenoDePrueba, "PEN"); err != nil {
		t.Skipf("no pude sembrar el embudo: %v", err)
	}
	embudo, err := repoVentas.EmbudoPorDefecto(ctx, duenoDePrueba)
	if err != nil {
		t.Skipf("no hay embudo por defecto: %v", err)
	}
	if len(embudo.Etapas) == 0 {
		t.Skip("el embudo no tiene etapas")
	}
	var negocio int64
	if err := pool.QueryRow(ctx, `
		insert into negocios (owner_id, embudo_id, etapa_id, titulo, posicion)
		values ($1, $2, $3, 'negocio de prueba', 0)
		returning id`, duenoDePrueba, embudo.ID, embudo.Etapas[0].ID).Scan(&negocio); err != nil {
		t.Fatalf("no pude crear el negocio: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from negocios where id = $1`, negocio)
	})

	crear("filtro vencida", &negocio, &ayer)
	crear("filtro hoy", &negocio, &hoy)
	crear("filtro manana", nil, &manana)
	crear("filtro sin fecha", nil, nil)

	titulos := func(filtro repositorios.FiltroTareas) []string {
		t.Helper()
		filas, err := repo.ListarTareasFiltradas(ctx, duenoDePrueba, filtro)
		if err != nil {
			t.Fatalf("no pude listar: %v", err)
		}
		salida := make([]string, 0, len(filas))
		for _, f := range filas {
			salida = append(salida, f.Titulo)
		}
		return salida
	}

	vencidas := titulos(repositorios.FiltroTareas{SoloAbiertas: true, Vencimiento: "vencidas"})
	// La vencida es de ayer, así que siempre tiene que estar. No se exige que
	// sea la única: «hoy» se cuenta por día de calendario y «vencida» por
	// instante, así que a las 21:00 la tarea de hoy ya venció y también sale.
	// Eso es correcto y no un fallo del filtro.
	if !contiene(vencidas, "filtro vencida") {
		t.Fatalf("falta la tarea vencida en %v", vencidas)
	}
	if contiene(vencidas, "filtro sin fecha") || contiene(vencidas, "filtro manana") {
		t.Fatalf("las vencidas no pueden traer tareas futuras o sin fecha: %v", vencidas)
	}

	delNegocio := titulos(repositorios.FiltroTareas{SoloAbiertas: true, Negocios: []int64{negocio}})
	if len(delNegocio) != 2 {
		t.Fatalf("las del negocio son %v", delNegocio)
	}

	combinado := titulos(repositorios.FiltroTareas{
		SoloAbiertas: true, Negocios: []int64{negocio}, Vencimiento: "hoy",
	})
	if len(combinado) != 1 || combinado[0] != "filtro hoy" {
		t.Fatalf("negocio + hoy dan %v", combinado)
	}

	sinFecha := titulos(repositorios.FiltroTareas{SoloAbiertas: true, Vencimiento: "sin_fecha"})
	if len(sinFecha) != 1 || sinFecha[0] != "filtro sin fecha" {
		t.Fatalf("las sin fecha son %v", sinFecha)
	}
}

// contiene dice si un título está en la lista. Los filtros se comprueban por
// pertenencia y no por igualdad exacta: «hoy» y «vencidas» pueden solaparse
// según la hora a la que se corra la prueba.
func contiene(lista []string, buscado string) bool {
	for _, s := range lista {
		if s == buscado {
			return true
		}
	}
	return false
}
