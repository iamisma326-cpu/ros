package servicios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

func TestCicloVivoDePregunta(t *testing.T) {
	chat := "test-vivo-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `delete from turnos where hilo_id in (select id from hilos where chat_jid = $1)`, chat)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatal(err)
	}

	id, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hilo.ID, Origen: "mensaje", SourceID: "vivo-1", Instruccion: "pide el catalogo",
	})
	if err != nil {
		t.Fatal(err)
	}

	arma := func() *servicios.Agente { return nil }
	st := &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, Armar: arma, EsperaMaxima: time.Hour}
	st.Drenar(ctx)

	if _, err := pool.Exec(ctx, `
		update turnos set estado='running', instruccion='pide el catalogo' where id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if err := repo.DejarEsperando(ctx, id, modelos.Pregunta{
		Texto: "¿todo o solo lo nuevo?", Opciones: []string{"todo", "nuevo"},
	}); err != nil {
		t.Fatal(err)
	}

	nuevo, err := st.EncolarMensaje(ctx, chat, "wamid.vivo-resp", "la 2")
	if err != nil {
		t.Fatal(err)
	}
	if !nuevo {
		t.Fatal("no encolo/reanudo nada")
	}

	var estado, instr string
	if err := pool.QueryRow(ctx,
		`select estado, instruccion from turnos where id=$1`, id).Scan(&estado, &instr); err != nil {
		t.Fatal(err)
	}
	t.Logf("estado=%s instruccion=%q", estado, instr)
	if estado != modelos.TurnoCorriendo {
		t.Errorf("estado=%q, queria running", estado)
	}
	if !contains(instr, "la 2") || !contains(instr, "pide el catalogo") {
		t.Errorf("instruccion perdió contexto: %q", instr)
	}
}
