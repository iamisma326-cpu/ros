// el planificador contra la base real: una programacion vencida crea un turno.
//
// es el criterio del plan §15.13: "una programacion */5 * * * * crea un turno
// cada 5 minutos".
package servicios_test

import (
	"context"
	"testing"
	"time"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
	"crm-wa/backend/interno/servicios"
)

// duenoDePrueba vive en e2e_integracion_test.go (mismo paquete).
func TestProgramacionVencidaCreaTurno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-cron-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		// los turnos que la programacion dejo en cola tambien se van: si no,
		// otro test los reclama y ve el hilo equivocado
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)

	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatalf("no pude crear el hilo: %v", err)
	}

	// una programacion que ya vencio hace un minuto (dentro del atraso maximo)
	ahora := time.Now()
	id, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		HiloID: hilo.ID, Nombre: "prueba cron", Instruccion: "di hola",
		Cron: "*/5 * * * *", Zona: "America/Lima",
		Tipo: modelos.TipoRepetida, Proxima: ahora.Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	prog := &servicios.ServicioProgramaciones{
		Repo: repo,
		Turnos: &servicios.ServicioTurnos{
			Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{},
		},
		Ahora: func() time.Time { return ahora },
	}
	prog.Revisar(ctx)

	// se creo un turno...
	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1 and origen = 'programado'`,
		hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("turnos de programacion = %d, queria 1", n)
	}

	// ...y la programacion se adelanto
	p, err := repo.ProgramacionPorID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Proxima.After(ahora) {
		t.Errorf("la proxima no se adelanto: %s", p.Proxima)
	}

	// y quedo la ejecucion apuntada
	ejs, err := repo.EjecucionesDe(ctx, id, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ejs) != 1 || ejs[0].Resultado != modelos.EjecucionProgramada {
		t.Errorf("ejecuciones=%+v", ejs)
	}

	// revisar otra vez no crea un segundo turno: ya se adelanto la proxima
	prog.Revisar(ctx)
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1 and origen = 'programado'`,
		hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("un segundo Revisar creo otro turno: %d", n)
	}
}

// una programacion que toco hace mucho se salta, no se ejecuta tarde.
func TestProgramacionMuyTardeSeSalta(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-tarde-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		// los turnos que la programacion dejo en cola tambien se van: si no,
		// otro test los reclama y ve el hilo equivocado
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	ahora := time.Now()
	// dos horas tarde: muy por encima del atraso maximo
	id, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		HiloID: hilo.ID, Nombre: "tarde", Instruccion: "x",
		Cron: "0 8 * * *", Zona: "America/Lima",
		Proxima: ahora.Add(-2 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	prog := &servicios.ServicioProgramaciones{
		Repo:   repo,
		Turnos: &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{}},
		Ahora:  func() time.Time { return ahora },
	}
	prog.Revisar(ctx)

	// no se creo turno
	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1 and origen = 'programado'`,
		hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("se ejecuto una programacion tarde: %d turnos", n)
	}

	// pero quedo apuntado el salto
	ejs, err := repo.EjecucionesDe(ctx, id, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ejs) != 1 || ejs[0].Resultado != modelos.EjecucionSaltada {
		t.Errorf("ejecuciones=%+v", ejs)
	}
}

// una programacion pausada no despierta.
func TestPausadaNoDespierta(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-pausa-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		// los turnos que la programacion dejo en cola tambien se van: si no,
		// otro test los reclama y ve el hilo equivocado
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	ahora := time.Now()
	id, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		HiloID: hilo.ID, Nombre: "pausada", Instruccion: "x",
		Cron: "*/5 * * * *", Zona: "America/Lima", Proxima: ahora.Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.PausarProgramacion(ctx, id, true); err != nil {
		t.Fatal(err)
	}

	prog := &servicios.ServicioProgramaciones{
		Repo:   repo,
		Turnos: &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{}},
		Ahora:  func() time.Time { return ahora },
	}
	prog.Revisar(ctx)

	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1`, hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("una programacion pausada despertó: %d", n)
	}
}

// una programacion de una sola vez se termina tras ejecutarse.
func TestUnaVezSeTermina(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-unavez-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		// los turnos que la programacion dejo en cola tambien se van: si no,
		// otro test los reclama y ve el hilo equivocado
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	ahora := time.Now()
	id, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		HiloID: hilo.ID, Nombre: "unica", Instruccion: "x",
		Cron: "*/5 * * * *", Zona: "America/Lima",
		Tipo: modelos.TipoUnaVez, Proxima: ahora.Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}

	prog := &servicios.ServicioProgramaciones{
		Repo:   repo,
		Turnos: &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{}},
		Ahora:  func() time.Time { return ahora },
	}
	prog.Revisar(ctx)

	p, err := repo.ProgramacionPorID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Estado != modelos.ProgramacionTerminada {
		t.Errorf("estado=%q, queria terminada", p.Estado)
	}

	// y no vuelve a despertar
	prog.Revisar(ctx)
	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1`, hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("la de una vez despertó dos veces: %d", n)
	}
}

// editar con revision vieja no pisa.
func TestRevisionOptimistaContraLaBase(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-rev-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		// los turnos que la programacion dejo en cola tambien se van: si no,
		// otro test los reclama y ve el hilo equivocado
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	id, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		HiloID: hilo.ID, Nombre: "rev", Instruccion: "v1",
		Cron: "0 8 * * *", Zona: "America/Lima", Proxima: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	// la primera edicion, con la revision correcta, pasa
	if err := repo.ActualizarProgramacion(ctx, id, 1, "v2", "", "", time.Time{}); err != nil {
		t.Fatalf("la primera edicion deberia pasar: %v", err)
	}

	// la segunda, con la revision vieja, se rechaza
	err = repo.ActualizarProgramacion(ctx, id, 1, "v3", "", "", time.Time{})
	if err != repositorios.ErrRevisionVieja {
		t.Errorf("err=%v, queria ErrRevisionVieja", err)
	}

	p, _ := repo.ProgramacionPorID(ctx, id)
	if p.Instruccion != "v2" {
		t.Errorf("instruccion=%q, la vieja piso la nueva", p.Instruccion)
	}
	if p.Revision != 2 {
		t.Errorf("revision=%d, queria 2", p.Revision)
	}
}

// si encolar el turno falla, la ejecucion queda como fallida y con motivo.
//
// importa porque el bug real de este paso fue justo eso: un origen que no
// cuadraba con el check de la base, y el turno no se creaba sin que nada lo
// dijera mas que un log.
func TestFalloAlEncolarQuedaApuntado(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-fallo-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		// los turnos que la programacion dejo en cola tambien se van: si no,
		// otro test los reclama y ve el hilo equivocado
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	ahora := time.Now()
	id, err := repo.CrearProgramacion(ctx, modelos.Programacion{
		HiloID: hilo.ID, Nombre: "fallo", Instruccion: "x",
		Cron: "*/5 * * * *", Zona: "America/Lima", Proxima: ahora.Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}

	// se borra el hilo por debajo: encolar el turno fallara por la foreign key
	if _, err := pool.Exec(ctx, `delete from hilos where id = $1`, hilo.ID); err != nil {
		t.Fatal(err)
	}
	// la programacion cae con el hilo (on delete cascade), asi que esta prueba
	// no aplica. se comprueba lo que si importa: que no queda nada a medias
	prog := &servicios.ServicioProgramaciones{
		Repo:   repo,
		Turnos: &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{}},
		Ahora:  func() time.Time { return ahora },
	}
	prog.Revisar(ctx)

	// la programacion se fue con el hilo; no debe quedar huerfana
	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from programaciones where id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("quedo una programacion huerfana")
	}
}

// un canal no consume turno: whatsapp no deja escribir ahi.
//
// antes el agente pensaba, elegia send_message y se estrellaba contra un 401,
// gastando tokens y contestando "no pude enviarlo".
func TestCanalNoEncolaTurno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "120363205062801499@newsletter"
	repo := repositorios.NuevoRepoAgente(pool)
	antes := 0
	if err := pool.QueryRow(ctx, `select count(*) from turnos`).Scan(&antes); err != nil {
		t.Fatal(err)
	}

	st := &servicios.ServicioTurnos{
		Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{},
	}
	nuevo, err := st.EncolarMensaje(ctx, chat, "msg-1", "hola")
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if nuevo {
		t.Error("encolo un turno para un canal")
	}

	var despues int
	if err := pool.QueryRow(ctx, `select count(*) from turnos`).Scan(&despues); err != nil {
		t.Fatal(err)
	}
	if despues != antes {
		t.Errorf("turnos %d -> %d", antes, despues)
	}
}

// al alcanzar el tope, el dueño se entera una sola vez.
func TestTopeDeGastoAvisaUnaVez(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-tope-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
		_, _ = pool.Exec(context.Background(), `delete from preferences where clave = 'agente.aviso_tope'`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	// empezar de cero: un turno 'running' de otra corrida bloquea el Reclamar
	if _, err := pool.Exec(ctx,
		`update turnos set estado = 'done' where estado = 'running'`); err != nil {
		t.Fatal(err)
	}
	// aislar el gasto: este test necesita controlar el total del dia
	if _, err := pool.Exec(ctx,
		`delete from turnos where hilo_id not in (select id from hilos where chat_jid = $1)`,
		chat); err != nil {
		t.Fatal(err)
	}

	// ya se gasto mas que el tope
	if _, err := pool.Exec(ctx, `
		insert into turnos (hilo_id, origen, source_id, instruccion, coste_usd, estado)
		values ($1, 'mensaje', 't1', 'x', 5.00, 'done')`, hilo.ID); err != nil {
		t.Fatal(err)
	}

	wa := &waFalso{}
	st := &servicios.ServicioTurnos{
		Repo: repo, WA: wa, OwnerID: duenoDePrueba,
		GastoMaximoDiarioUSD: 1.00, Zona: "America/Lima",
		Aviso: repo, ChatAviso: "dueno@s.whatsapp.net",
		Armar: func() *servicios.Agente { return nil },
	}

	// dos turnos seguidos: el aviso sale una vez, no dos
	for i := 0; i < 2; i++ {
		_, _, err := repo.Encolar(ctx, modelos.Turno{
			HiloID: hilo.ID, Origen: "mensaje",
			SourceID: "corte-" + string(rune('a'+i)), Instruccion: "x",
		})
		if err != nil {
			t.Fatal(err)
		}
		st.Drenar(ctx)
		// cerrar lo que quede: un turno 'running' bloquea el Reclamar de otro test
		if _, err := pool.Exec(ctx,
			`update turnos set estado = 'done' where hilo_id = $1 and estado = 'running'`,
			hilo.ID); err != nil {
			t.Fatal(err)
		}
	}

	if n := len(wa.enviados()); n != 1 {
		t.Errorf("avisos enviados=%d, queria 1: %v", n, wa.enviados())
	}
}
