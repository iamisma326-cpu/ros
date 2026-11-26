package repositorios_test

import (
	"context"
	"testing"

	"ros/backend/interno/repositorios"
)

func TestLaPaginacionNoRepiteLoFijado(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoBandeja(pool)
	ctx := context.Background()
	jids := []string{
		"51900000101@s.whatsapp.net",
		"51900000102@s.whatsapp.net",
		"51900000103@s.whatsapp.net",
	}
	limpiar := func() {
		for _, jid := range jids {
			_, _ = pool.Exec(context.Background(), `delete from messages where chat_jid = $1`, jid)
			_, _ = pool.Exec(context.Background(), `delete from conversations where chat_jid = $1`, jid)
			_, _ = pool.Exec(context.Background(), `delete from contacts where jid = $1`, jid)
		}
	}
	limpiar()
	t.Cleanup(limpiar)

	nombre := "Paginacion fijada"
	for i, jid := range jids {
		if err := repo.Asegurar(ctx, jid); err != nil {
			t.Fatalf("no pude asegurar %s: %v", jid, err)
		}
		if _, err := pool.Exec(ctx,
			`insert into contacts (jid, num, nombre) values ($1, $2, $3)
			 on conflict (jid) do update set nombre = excluded.nombre`,
			jid, "+5190000010"+string(rune('1'+i)), nombre); err != nil {
			t.Fatalf("no pude guardar el contacto %s: %v", jid, err)
		}
		if _, err := pool.Exec(ctx,
			`insert into messages (msg_id, chat_jid, sender_jid, from_me, ts, kind, texto)
			 values ($1, $2, $2, false, now() - make_interval(hours => $3), 'texto', $4)`,
			"bandeja-pagina-"+jid, jid, i+1, "mensaje "+jid); err != nil {
			t.Fatalf("no pude guardar el mensaje %s: %v", jid, err)
		}
	}

	// La conversacion mas vieja se fija: debe abrir la primera pagina y no
	// repetirse en la segunda.
	if err := repo.Fijar(ctx, jids[2], true); err != nil {
		t.Fatalf("no pude fijar: %v", err)
	}

	primera, err := repo.Listar(ctx, repositorios.FiltroBandeja{Busqueda: nombre, Limite: 2})
	if err != nil {
		t.Fatalf("no pude listar la primera pagina: %v", err)
	}
	if len(primera.Filas) != 2 || !primera.HayMas || primera.SiguienteFecha == nil {
		t.Fatalf("primera pagina inesperada: %+v", primera)
	}
	if primera.Filas[0].ChatJID != jids[2] || primera.Filas[0].Fijada != true {
		t.Fatalf("lo fijado no abre la lista: %+v", primera.Filas)
	}
	if primera.SiguienteFijada {
		t.Fatalf("el cursor no debe quedar dentro del grupo fijado: %+v", primera)
	}

	segunda, err := repo.Listar(ctx, repositorios.FiltroBandeja{
		Busqueda:    nombre,
		Limite:      2,
		Antes:       *primera.SiguienteFecha,
		AntesJID:    primera.SiguienteJID,
		AntesFijada: primera.SiguienteFijada,
	})
	if err != nil {
		t.Fatalf("no pude listar la segunda pagina: %v", err)
	}
	if len(segunda.Filas) != 1 {
		t.Fatalf("la segunda pagina debe traer solo la conversacion restante: %+v", segunda.Filas)
	}
	if segunda.Filas[0].ChatJID != jids[1] {
		t.Fatalf("la conversacion fijada se repitio o falto una: %+v", segunda.Filas)
	}
	if segunda.HayMas {
		t.Fatalf("no deberia haber una tercera pagina: %+v", segunda)
	}
}
