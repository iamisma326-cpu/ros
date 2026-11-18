package servicios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

func prepararHilo(t *testing.T, chat string) (*repositorios.RepoAgente, int64) {
	t.Helper()
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)

	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `update turnos set estado='done' where estado='running'`)
		_, _ = pool.Exec(c, `delete from turnos where hilo_id in (select id from hilos where chat_jid = $1)`, chat)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	hilo, err := repo.HiloDeChat(context.Background(), duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}
	return repo, hilo.ID
}

func TestPreguntaDejaElTurnoEsperando(t *testing.T) {
	chat := "test-espera-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	repo, hiloID := prepararHilo(t, chat)
	ctx := context.Background()

	id, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hiloID, Origen: "mensaje", SourceID: "p1", Instruccion: "pide el catalogo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Reclamar(ctx, hiloID); err != nil {
		t.Fatal(err)
	}

	preg := modelos.Pregunta{
		Texto:    "¿Mando el catalogo completo o solo lo nuevo?",
		Opciones: []string{"todo", "solo lo nuevo"},
	}
	if err := repo.DejarEsperando(ctx, id, preg); err != nil {
		t.Fatal(err)
	}

	viva, ok, err := repo.PreguntaViva(ctx, hiloID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("no encontre la pregunta viva")
	}
	if viva.ID != id {
		t.Errorf("id=%d, queria %d", viva.ID, id)
	}
	if viva.Pregunta == nil || viva.Pregunta.Texto != preg.Texto {
		t.Errorf("la pregunta no se guardo: %+v", viva.Pregunta)
	}
	if len(viva.Pregunta.Opciones) != 2 {
		t.Errorf("opciones=%v", viva.Pregunta.Opciones)
	}
	if viva.Estado != modelos.TurnoEsperando {
		t.Errorf("estado=%q", viva.Estado)
	}
}

func TestRespuestaReanudaElMismoTurno(t *testing.T) {
	chat := "test-reanuda-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	repo, hiloID := prepararHilo(t, chat)
	ctx := context.Background()

	id, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hiloID, Origen: "mensaje", SourceID: "r1", Instruccion: "pide el catalogo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Reclamar(ctx, hiloID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DejarEsperando(ctx, id, modelos.Pregunta{
		Texto: "¿todo o solo lo nuevo?", Opciones: []string{"todo", "nuevo"},
	}); err != nil {
		t.Fatal(err)
	}

	st := &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba}
	nuevo, err := st.EncolarMensaje(ctx, chat, "wamid.resp", "la 2")
	if err != nil {
		t.Fatal(err)
	}
	if !nuevo {
		t.Error("no dijo que habia trabajo nuevo")
	}

	hubo, ok, err := repo.PreguntaViva(ctx, hiloID)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("la pregunta sigue viva: el turno debia reanudarse")
	}
	_ = hubo

	var estado, instruccion string
	if err := repoQueryRow(t, ctx, repo,
		`select estado, instruccion from turnos where id = $1`, []any{id}, &estado, &instruccion); err != nil {
		t.Fatal(err)
	}
	if estado != modelos.TurnoCorriendo {
		t.Errorf("estado=%q, queria running", estado)
	}
	if !contains(instruccion, "pide el catalogo") {
		t.Errorf("se perdio la instruccion original: %q", instruccion)
	}
	if !contains(instruccion, "la 2") {
		t.Errorf("no se añadio la respuesta: %q", instruccion)
	}

	var cuantos int
	if err := repoQueryRow(t, ctx, repo,
		`select count(*) from turnos where hilo_id = $1`, []any{hiloID}, &cuantos); err != nil {
		t.Fatal(err)
	}
	if cuantos != 1 {
		t.Errorf("hay %d turnos, queria 1: la respuesta abrio un turno de mas", cuantos)
	}
}

func TestPreguntaCaducadaNoReanuda(t *testing.T) {
	chat := "test-caduca-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	repo, hiloID := prepararHilo(t, chat)
	ctx := context.Background()

	id, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hiloID, Origen: "mensaje", SourceID: "c1", Instruccion: "pide el catalogo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Reclamar(ctx, hiloID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DejarEsperando(ctx, id, modelos.Pregunta{Texto: "¿todo o nuevo?"}); err != nil {
		t.Fatal(err)
	}

	pool := abrirPool(t)
	if _, err := pool.Exec(ctx, `
		update turnos set esperando_desde = now() - interval '2 days' where id = $1`, id); err != nil {
		t.Fatal(err)
	}

	st := &servicios.ServicioTurnos{
		Repo: repo, OwnerID: duenoDePrueba, EsperaMaxima: 12 * time.Hour,
	}
	if _, err := st.EncolarMensaje(ctx, chat, "wamid.tarde", "ok"); err != nil {
		t.Fatal(err)
	}

	var estado string
	if err := repoQueryRow(t, ctx, repo,
		`select estado from turnos where id = $1`, []any{id}, &estado); err != nil {
		t.Fatal(err)
	}
	if estado != modelos.TurnoCancelado {
		t.Errorf("estado de la vieja=%q, queria cancelled", estado)
	}

	var cuantos int
	if err := repoQueryRow(t, ctx, repo,
		`select count(*) from turnos where hilo_id = $1 and id <> $2`, []any{hiloID, id}, &cuantos); err != nil {
		t.Fatal(err)
	}
	if cuantos != 1 {
		t.Errorf("turnos nuevos=%d, queria 1", cuantos)
	}
}

func TestSoloUnaPreguntaPorHilo(t *testing.T) {
	chat := "test-una-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	repo, hiloID := prepararHilo(t, chat)
	ctx := context.Background()

	primera, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hiloID, Origen: "mensaje", SourceID: "u1", Instruccion: "primera",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Reclamar(ctx, hiloID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DejarEsperando(ctx, primera, modelos.Pregunta{Texto: "¿A o B?"}); err != nil {
		t.Fatal(err)
	}

	pool := abrirPool(t)
	if _, err := pool.Exec(ctx, `
		update turnos set esperando_desde = now() - interval '2 days' where id = $1`, primera); err != nil {
		t.Fatal(err)
	}

	st := &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, EsperaMaxima: time.Hour}
	if _, err := st.EncolarMensaje(ctx, chat, "wamid.n2", "mejor lo de antes"); err != nil {
		t.Fatal(err)
	}

	var viva int
	if err := repoQueryRow(t, ctx, repo,
		`select count(*) from turnos where hilo_id = $1 and estado = 'esperando'`,
		[]any{hiloID}, &viva); err != nil {
		t.Fatal(err)
	}
	if viva > 1 {
		t.Errorf("hay %d preguntas vivas, queria como mucho 1", viva)
	}
}

func repoQueryRow(t *testing.T, ctx context.Context, _ *repositorios.RepoAgente, sql string, args []any, dst ...any) error {
	t.Helper()
	return abrirPool(t).QueryRow(ctx, sql, args...).Scan(dst...)
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestEncolarWebReanudaLaPregunta(t *testing.T) {
	ctx := context.Background()
	repo, hiloID := prepararHilo(t, "web:reanudar@test")

	st := &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, EsperaMaxima: time.Hour}

	idPregunta, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID:      hiloID,
		Origen:      "mensaje",
		Instruccion: "organiza la agenda",
		Canal:       modelos.CanalWeb,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Reclamar(ctx, hiloID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DejarEsperando(ctx, idPregunta, modelos.Pregunta{
		Texto:    "¿Prefieres que llame o que escriba un correo?",
		Opciones: []string{"Llamar", "Correo"},
	}); err != nil {
		t.Fatal(err)
	}

	hilo, err := repo.HiloPorID(ctx, hiloID)
	if err != nil {
		t.Fatal(err)
	}

	id, nuevo, err := st.EncolarWeb(ctx, hilo, "Correo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if nuevo {
		t.Error("la respuesta creo un turno nuevo en vez de reanudar el que pregunto")
	}
	if id != idPregunta {
		t.Errorf("se reanudo el turno %d, esperaba el %d", id, idPregunta)
	}

	var estado, instruccion string
	if err := repoQueryRow(t, ctx, repo,
		`select estado, instruccion from turnos where id = $1`,
		[]any{idPregunta}, &estado, &instruccion); err != nil {
		t.Fatal(err)
	}
	if estado != modelos.TurnoCorriendo {
		t.Errorf("el turno quedo en %q, esperaba %q", estado, modelos.TurnoCorriendo)
	}
	if !contains(instruccion, "organiza la agenda") {
		t.Errorf("la instruccion original se perdio: %q", instruccion)
	}
	if !contains(instruccion, "Correo") {
		t.Errorf("la respuesta del dueno no llego al turno: %q", instruccion)
	}

	var vivas int
	if err := repoQueryRow(t, ctx, repo,
		`select count(*) from turnos where hilo_id = $1 and estado = 'esperando'`,
		[]any{hiloID}, &vivas); err != nil {
		t.Fatal(err)
	}
	if vivas != 0 {
		t.Errorf("quedaron %d preguntas esperando despues de responder", vivas)
	}
}
