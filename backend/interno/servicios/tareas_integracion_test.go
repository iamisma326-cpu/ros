package servicios_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El recordatorio contra la base de verdad.
//
// La promesa de la fase 4 es "se crea una tarea con vencimiento y el agente la
// encuentra al dia siguiente". Esto lo comprueba en el unico sitio donde se
// puede comprobar: encolando turnos reales y mirando que la tarea quede marcada.

func TestLaTareaVencidaDespiertaAlAgenteUnaSolaVez(t *testing.T) {
	servicio, owner, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	pool := poolDeProduccion(t)
	repo := repositorios.NuevoRepoAgente(pool)

	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar el embudo: %v", err)
	}

	tareas := servicios.NuevoServicioTareas(repo, servicio, owner, "America/Lima")

	// el chat donde vive el agente. El hilo lo crea HiloDeChat si no existe.
	chat := "web:" + owner
	hilo, err := repo.HiloDeChat(ctx, owner, chat)
	if err != nil {
		t.Fatalf("no pude abrir el hilo: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `delete from turnos where hilo_id = $1`, hilo.ID)
		_, _ = pool.Exec(ctx, `delete from hilos where id = $1`, hilo.ID)
		_, _ = pool.Exec(ctx, `delete from tareas where owner_id = $1`, owner)
	}()

	negocio, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "clinica"})
	if err != nil {
		t.Fatalf("no pude crear el negocio: %v", err)
	}

	manana := time.Now().Add(26 * time.Hour)
	tarea, err := tareas.Crear(ctx, servicios.NuevaTarea{
		Titulo:      "llamar a la clinica",
		Vence:       &manana,
		NegocioUUID: negocio.UUID.String(),
	})
	if err != nil {
		t.Fatalf("no pude crear la tarea: %v", err)
	}
	if tarea.NegocioID == nil || *tarea.NegocioID != negocio.ID {
		t.Fatalf("la tarea quedo sin negocio: %+v", tarea.NegocioID)
	}

	recordador := &servicios.RecordadorDeTareas{Tareas: tareas, Repo: repo, Chat: chat}

	// todavia no vencio: no hay nada que avisar
	recordador.Revisar(ctx)
	if turnos := turnosDelHilo(t, pool, hilo.ID); turnos != 0 {
		t.Fatalf("aviso de una tarea que todavia no vence: %d turnos", turnos)
	}

	// pasa el dia: la fecha pasa al pasado
	if _, err := pool.Exec(ctx, `update tareas set vence = now() - interval '2 hours' where id = $1`, tarea.ID); err != nil {
		t.Fatalf("no pude mover la fecha: %v", err)
	}

	recordador.Revisar(ctx)
	turnos := turnosDelHilo(t, pool, hilo.ID)
	if turnos != 1 {
		t.Fatalf("esperaba un turno de aviso y hay %d", turnos)
	}

	// el turno dice que tarea es y no le pide escribirle al cliente
	var instruccion string
	if err := pool.QueryRow(ctx, `select instruccion from turnos where hilo_id = $1`, hilo.ID).Scan(&instruccion); err != nil {
		t.Fatalf("no pude leer el turno: %v", err)
	}
	if !strings.Contains(instruccion, "llamar a la clinica") {
		t.Errorf("el aviso no nombra la tarea: %q", instruccion)
	}
	if !strings.Contains(instruccion, "No escribas a ningún cliente") {
		t.Errorf("el aviso tiene que frenar al agente antes de que le escriba al cliente: %q", instruccion)
	}

	// la tarea quedo marcada: no se repite el aviso en la siguiente vuelta
	var recordada *time.Time
	if err := pool.QueryRow(ctx, `select recordada from tareas where id = $1`, tarea.ID).Scan(&recordada); err != nil {
		t.Fatalf("no pude leer recordada: %v", err)
	}
	if recordada == nil {
		t.Fatal("la tarea no quedo marcada como recordada")
	}

	recordador.Revisar(ctx)
	if turnos := turnosDelHilo(t, pool, hilo.ID); turnos != 1 {
		t.Errorf("el aviso se repitio: hay %d turnos", turnos)
	}
}

// Una tarea que se repite tiene que poder avisar otra vez cuando vuelve a
// vencer. Si `recordada` no se limpiara al rodar, la segunda vuelta se quedaria
// muda para siempre y el dueno lo descubriria tarde.
func TestLaTareaQueSeRepiteVuelveAAvisar(t *testing.T) {
	servicio, owner, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	pool := poolDeProduccion(t)
	repo := repositorios.NuevoRepoAgente(pool)

	tareas := servicios.NuevoServicioTareas(repo, servicio, owner, "America/Lima")
	chat := "web:" + owner
	hilo, err := repo.HiloDeChat(ctx, owner, chat)
	if err != nil {
		t.Fatalf("no pude abrir el hilo: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `delete from turnos where hilo_id = $1`, hilo.ID)
		_, _ = pool.Exec(ctx, `delete from hilos where id = $1`, hilo.ID)
		_, _ = pool.Exec(ctx, `delete from tareas where owner_id = $1`, owner)
	}()

	ayer := time.Now().Add(-24 * time.Hour)
	tarea, err := tareas.Crear(ctx, servicios.NuevaTarea{
		Titulo: "revisar la caja", Vence: &ayer, Recurrencia: modelos.RecurrenciaDiaria,
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	recordador := &servicios.RecordadorDeTareas{Tareas: tareas, Repo: repo, Chat: chat}
	recordador.Revisar(ctx)
	if turnos := turnosDelHilo(t, pool, hilo.ID); turnos != 1 {
		t.Fatalf("esperaba un turno y hay %d", turnos)
	}

	// el dueno la hace: no se cierra, se va a manana
	rodeada, err := tareas.Terminar(ctx, tarea.ID, "dueno")
	if err != nil {
		t.Fatalf("no pude terminar: %v", err)
	}
	if rodeada.Estado != modelos.TareaPendiente {
		t.Errorf("la tarea recurrente quedo %q: tenia que seguir pendiente", rodeada.Estado)
	}
	if rodeada.Recordada != nil {
		t.Error("quedo marcada como recordada: la proxima vuelta no avisaria")
	}
	if rodeada.Vence == nil || !rodeada.Vence.After(time.Now()) {
		t.Errorf("la fecha nueva tiene que ser futura: %v", rodeada.Vence)
	}

	// no vence: silencio
	recordador.Revisar(ctx)
	if turnos := turnosDelHilo(t, pool, hilo.ID); turnos != 1 {
		t.Errorf("aviso de una tarea que ya no esta vencida: %d turnos", turnos)
	}

	// y cuando vuelve a vencer, avisa otra vez
	if _, err := pool.Exec(ctx, `update tareas set vence = now() - interval '1 hour' where id = $1`, tarea.ID); err != nil {
		t.Fatalf("no pude mover la fecha: %v", err)
	}
	recordador.Revisar(ctx)
	if turnos := turnosDelHilo(t, pool, hilo.ID); turnos != 2 {
		t.Errorf("la segunda vuelta no aviso: hay %d turnos", turnos)
	}
}

// El agente tiene que poder ver las tareas de un negocio, que es como las
// encuentra cuando le preguntan por esa venta.
func TestElAgenteVeLasTareasDelNegocio(t *testing.T) {
	servicio, owner, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	pool := poolDeProduccion(t)
	repo := repositorios.NuevoRepoAgente(pool)

	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar: %v", err)
	}
	tareas := servicios.NuevoServicioTareas(repo, servicio, owner, "America/Lima")
	defer func() { _, _ = pool.Exec(ctx, `delete from tareas where owner_id = $1`, owner) }()

	conTarea, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "con tarea"})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	sinTarea, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "sin tarea"})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	fecha := time.Now().Add(48 * time.Hour)
	if _, err := tareas.Crear(ctx, servicios.NuevaTarea{
		Titulo: "mandar cotizacion", Vence: &fecha, NegocioUUID: conTarea.UUID.String(),
	}); err != nil {
		t.Fatalf("no pude crear la tarea: %v", err)
	}

	suyas, err := tareas.DelNegocio(ctx, conTarea.UUID.String(), true, 20)
	if err != nil {
		t.Fatalf("no pude leer las tareas: %v", err)
	}
	if len(suyas) != 1 || suyas[0].Titulo != "mandar cotizacion" {
		t.Fatalf("las tareas del negocio salieron mal: %+v", suyas)
	}

	otras, err := tareas.DelNegocio(ctx, sinTarea.UUID.String(), true, 20)
	if err != nil {
		t.Fatalf("no pude leer las tareas: %v", err)
	}
	if len(otras) != 0 {
		t.Errorf("el negocio sin tareas devolvio %d", len(otras))
	}

	// y al terminarla deja de aparecer entre las abiertas
	if _, err := tareas.Terminar(ctx, suyas[0].ID, "dueno"); err != nil {
		t.Fatalf("no pude terminarla: %v", err)
	}
	abiertas, err := tareas.DelNegocio(ctx, conTarea.UUID.String(), true, 20)
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	if len(abiertas) != 0 {
		t.Errorf("una tarea hecha sigue entre las abiertas: %d", len(abiertas))
	}
	todas, err := tareas.DelNegocio(ctx, conTarea.UUID.String(), false, 20)
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	if len(todas) != 1 {
		t.Errorf("el historial del negocio perdio la tarea hecha: %d", len(todas))
	}
}

// Un negocio de otro dueno no existe para este: decir "existe pero no es tuyo"
// es contar cosas que no tocan.
func TestNoSeCuelgaUnaTareaDeUnNegocioAjeno(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	pool := poolDeProduccion(t)
	repo := repositorios.NuevoRepoAgente(pool)

	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar: %v", err)
	}
	ajeno, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "de otro"})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	otroDueno := servicios.NuevoServicioTareas(repo, servicio, "otro-"+uuid.NewString(), "UTC")

	if _, err := otroDueno.Crear(ctx, servicios.NuevaTarea{
		Titulo: "colada", NegocioUUID: ajeno.UUID.String(),
	}); err == nil {
		t.Error("se pudo colgar una tarea de un negocio de otro dueno")
	}
}

func turnosDelHilo(t *testing.T, pool *pgxpool.Pool, hiloID int64) int {
	t.Helper()
	var cuantos int
	if err := pool.QueryRow(context.Background(),
		`select count(*) from turnos where hilo_id = $1`, hiloID).Scan(&cuantos); err != nil {
		t.Fatalf("no pude contar los turnos: %v", err)
	}
	return cuantos
}
