// el gasto se cuenta por el dia del dueño, no por el del servidor.
//
// la base corre en GMT. con `current_date` el tope se reiniciaba a las 7 de la
// tarde en Lima, justo cuando mas se usa el CRM.
package repositorios_test

import (
	"context"
	"testing"
	"time"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

func TestGastoDeHoyUsaLaZonaDelDueno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	// el gasto se cuenta por owner: con uno propio, los turnos de otros tests
	// no contaminan la medida
	dueno := "dueno-gasto-" + time.Now().Format("150405.000000")

	chat := "test-gasto-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `update turnos set estado='done' where estado='running'`)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	hilo, err := repo.HiloDeChat(ctx, dueno, chat)
	if err != nil {
		t.Fatal(err)
	}

	// un turno de hoy con coste
	_, err = pool.Exec(ctx, `
		insert into turnos (hilo_id, origen, source_id, instruccion, coste_usd)
		values ($1, 'mensaje', 'g1', 'x', 0.25)`, hilo.ID)
	if err != nil {
		t.Fatal(err)
	}

	enLima, err := repo.GastoDeHoy(ctx, dueno, "America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	if enLima < 0.25 {
		t.Errorf("gasto en lima=%.4f, deberia incluir el turno de hoy", enLima)
	}

	// y el desglose cuadra
	g, err := repo.GastoDesglosado(ctx, dueno, "America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	if g.Turnos != 1 {
		t.Errorf("turnos=%d", g.Turnos)
	}
	if g.CosteUSD != 0.25 {
		t.Errorf("coste=%.4f", g.CosteUSD)
	}
}

// un turno de anteayer no cuenta para el tope de hoy.
func TestGastoNoCuentaDiasViejos(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	dueno := "dueno-viejo-" + time.Now().Format("150405.000000")

	chat := "test-viejo-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `update turnos set estado='done' where estado='running'`)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	hilo, err := repo.HiloDeChat(ctx, dueno, chat)
	if err != nil {
		t.Fatal(err)
	}

	// anteayer a mediodia en Lima
	_, err = pool.Exec(ctx, `
		insert into turnos (hilo_id, origen, source_id, instruccion, coste_usd, creado)
		values ($1, 'mensaje', 'v1', 'x', 9.99,
		        (now() at time zone 'America/Lima' - interval '2 days') at time zone 'America/Lima')`,
		hilo.ID)
	if err != nil {
		t.Fatal(err)
	}

	g, err := repo.GastoDeHoy(ctx, dueno, "America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	if g >= 9.99 {
		t.Errorf("gasto=%.4f: contó un turno de anteayer", g)
	}
}

// el aviso de tope no se repite el mismo dia.
func TestAvisoTopeUnaVezAlDia(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	clave := "test.aviso_tope." + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from preferences where clave = $1`, clave)
	})

	// la primera vez no hay aviso
	ya, err := repo.AvisoTopeEnviado(ctx, clave, "America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	if ya {
		t.Error("dijo que ya aviso sin haber avisado")
	}

	if err := repo.MarcarAvisoTope(ctx, clave, "America/Lima"); err != nil {
		t.Fatal(err)
	}

	ya, err = repo.AvisoTopeEnviado(ctx, clave, "America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	if !ya {
		t.Error("no recordo el aviso del mismo dia")
	}

	// marcarlo otra vez no falla (es upsert)
	if err := repo.MarcarAvisoTope(ctx, clave, "America/Lima"); err != nil {
		t.Errorf("marcar dos veces fallo: %v", err)
	}
}

// el desglose trae los fallidos aparte, para ver si el agente se cae.
func TestGastoDesglosadoCuentaFallidos(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	dueno := "dueno-fallidos-" + time.Now().Format("150405.000000")

	chat := "test-fallidos-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `update turnos set estado='done' where estado='running'`)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	hilo, err := repo.HiloDeChat(ctx, dueno, chat)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
		insert into turnos (hilo_id, origen, source_id, instruccion, coste_usd, estado)
		values ($1, 'mensaje', 'f1', 'x', 0.10, 'done'),
		       ($1, 'mensaje', 'f2', 'x', 0.20, 'failed')`, hilo.ID); err != nil {
		t.Fatal(err)
	}

	g, err := repo.GastoDesglosado(ctx, dueno, "America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	if g.Turnos != 2 {
		t.Errorf("turnos=%d", g.Turnos)
	}
	if g.TurnosFallidos != 1 {
		t.Errorf("fallidos=%d", g.TurnosFallidos)
	}
	_ = modelos.TurnoFallido
}

// el turno que espera respuesta tiene que traer su pregunta a la vista.
//
// sin ella la interfaz muestra un turno "esperando" sin decir de que, que es
// peor que no mostrarlo.
func TestTurnosRecientesTraenLaPregunta(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	dueno := "dueno-lista-" + time.Now().Format("150405.000000")
	chat := "test-pregunta-lista-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		c := context.Background()
		// un turno 'running' abierto bloquea el Reclamar de otros tests
		_, _ = pool.Exec(c, `update turnos set estado='done' where estado='running'`)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	hilo, err := repo.HiloDeChat(ctx, dueno, chat)
	if err != nil {
		t.Fatal(err)
	}

	id, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hilo.ID, Origen: "mensaje", SourceID: "pl-1", Instruccion: "pide el catalogo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Reclamar(ctx, hilo.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DejarEsperando(ctx, id, modelos.Pregunta{
		Texto: "¿oficina o casa?", Opciones: []string{"oficina", "casa"},
	}); err != nil {
		t.Fatal(err)
	}

	turnos, err := repo.TurnosRecientes(ctx, dueno, 20)
	if err != nil {
		t.Fatal(err)
	}

	var encontrado *modelos.Turno
	for i := range turnos {
		if turnos[i].ID == id {
			encontrado = &turnos[i]
		}
	}
	if encontrado == nil {
		t.Fatal("el turno no aparece en la lista")
	}
	if encontrado.Pregunta == nil {
		t.Fatal("el turno viene sin pregunta: la interfaz no puede decir a que espera")
	}
	if encontrado.Pregunta.Texto != "¿oficina o casa?" {
		t.Errorf("pregunta=%q", encontrado.Pregunta.Texto)
	}
	if len(encontrado.Pregunta.Opciones) != 2 {
		t.Errorf("opciones=%v", encontrado.Pregunta.Opciones)
	}
	if encontrado.EsperandoDesde == nil {
		t.Error("no trae desde cuando espera")
	}
}
