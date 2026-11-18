package servicios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

func TestProgramacionVencidaCreaTurno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-cron-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)

	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatalf("no pude crear el hilo: %v", err)
	}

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

	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1 and origen = 'programado'`,
		hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("turnos de programacion = %d, queria 1", n)
	}

	p, err := repo.ProgramacionPorID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Proxima.After(ahora) {
		t.Errorf("la proxima no se adelanto: %s", p.Proxima)
	}

	ejs, err := repo.EjecucionesDe(ctx, id, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ejs) != 1 || ejs[0].Resultado != modelos.EjecucionProgramada {
		t.Errorf("ejecuciones=%+v", ejs)
	}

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

func TestProgramacionMuyTardeSeSalta(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-tarde-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		_, _ = pool.Exec(context.Background(), `delete from turnos where hilo_id not in (select id from hilos)`)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	ahora := time.Now()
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

	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from turnos where hilo_id = $1 and origen = 'programado'`,
		hilo.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("se ejecuto una programacion tarde: %d turnos", n)
	}

	ejs, err := repo.EjecucionesDe(ctx, id, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ejs) != 1 || ejs[0].Resultado != modelos.EjecucionSaltada {
		t.Errorf("ejecuciones=%+v", ejs)
	}
}

func TestPausadaNoDespierta(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-pausa-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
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

func TestUnaVezSeTermina(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-unavez-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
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

func TestRevisionOptimistaContraLaBase(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-rev-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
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

	if err := repo.ActualizarProgramacion(ctx, id, 1, "v2", "", "", time.Time{}); err != nil {
		t.Fatalf("la primera edicion deberia pasar: %v", err)
	}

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

func TestFalloAlEncolarQuedaApuntado(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-fallo-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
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

	if _, err := pool.Exec(ctx, `delete from hilos where id = $1`, hilo.ID); err != nil {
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
		`select count(*) from programaciones where id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("quedo una programacion huerfana")
	}
}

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

	if _, err := pool.Exec(ctx,
		`update turnos set estado = 'done' where estado = 'running'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`delete from turnos where hilo_id not in (select id from hilos where chat_jid = $1)`,
		chat); err != nil {
		t.Fatal(err)
	}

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

	for i := 0; i < 2; i++ {
		_, _, err := repo.Encolar(ctx, modelos.Turno{
			HiloID: hilo.ID, Origen: "mensaje",
			SourceID: "corte-" + string(rune('a'+i)), Instruccion: "x",
		})
		if err != nil {
			t.Fatal(err)
		}
		st.Drenar(ctx)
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
