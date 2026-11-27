package repositorios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
)

func TestLaBandejaLeeYCambiaLaConversacion(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoBandeja(pool)
	ctx := context.Background()
	jid := "51900000001@s.whatsapp.net"
	limpiar := func() {
		_, _ = pool.Exec(context.Background(), `delete from notas_conversacion where chat_jid = $1`, jid)
		_, _ = pool.Exec(context.Background(), `delete from messages where chat_jid = $1`, jid)
		_, _ = pool.Exec(context.Background(), `delete from conversations where chat_jid = $1`, jid)
		_, _ = pool.Exec(context.Background(), `delete from contacts where jid = $1`, jid)
	}
	limpiar()
	t.Cleanup(limpiar)

	if err := repo.Asegurar(ctx, jid); err != nil {
		t.Fatalf("no pude asegurar la conversacion: %v", err)
	}
	if _, err := pool.Exec(ctx, `insert into contacts (jid, num, nombre) values ($1, $2, $3) on conflict (jid) do update set nombre = excluded.nombre`, jid, "+51900000001", "Cliente Bandeja"); err != nil {
		t.Fatalf("no pude guardar el contacto: %v", err)
	}
	if _, err := pool.Exec(ctx, `insert into messages (msg_id, chat_jid, sender_jid, from_me, ts, kind, texto) values ($1, $2, $2, false, now() - interval '2 minutes', 'texto', 'hola')`, "bandeja-in-1", jid); err != nil {
		t.Fatalf("no pude guardar el mensaje: %v", err)
	}

	pagina, err := repo.Listar(ctx, repositorios.FiltroBandeja{Busqueda: "Cliente Bandeja", Limite: 10})
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if len(pagina.Filas) != 1 || pagina.Filas[0].NoLeidos != 1 {
		t.Fatalf("la conversacion no llego con su no leido: %+v", pagina.Filas)
	}
	if pagina.Filas[0].Nombre != "Cliente Bandeja" {
		t.Fatalf("el nombre no se leyo del contacto: %q", pagina.Filas[0].Nombre)
	}

	resumen, err := repo.Resumen(ctx)
	if err != nil {
		t.Fatalf("no pude leer el resumen: %v", err)
	}
	if resumen.NoLeidos < 1 {
		t.Fatalf("el resumen no cuenta el no leido: %+v", resumen)
	}

	detalle, err := repo.PorJID(ctx, jid)
	if err != nil {
		t.Fatalf("no pude leer el detalle: %v", err)
	}
	if detalle.Nombre != "Cliente Bandeja" || detalle.UltimoTexto != "hola" {
		t.Fatalf("el detalle no tiene el ultimo mensaje: %+v", detalle)
	}

	mensajes, hayMas, err := repo.Mensajes(ctx, jid, 1, 0)
	if err != nil || hayMas || len(mensajes) != 1 {
		t.Fatalf("no pude leer el hilo: %v hayMas=%v len=%d", err, hayMas, len(mensajes))
	}

	if err := repo.MarcarLeido(ctx, jid); err != nil {
		t.Fatalf("no pude marcar leido: %v", err)
	}
	if err := repo.CambiarEstado(ctx, jid, "pendiente"); err != nil {
		t.Fatalf("no pude cambiar el estado: %v", err)
	}
	if err := repo.Fijar(ctx, jid, true); err != nil {
		t.Fatalf("no pude fijar: %v", err)
	}
	if err := repo.GuardarEtiquetas(ctx, jid, []string{"Mayorista", "lima"}); err != nil {
		t.Fatalf("no pude guardar etiquetas: %v", err)
	}
	nota, err := repo.AgregarNota(ctx, jid, "llamar manana", "dueno")
	if err != nil {
		t.Fatalf("no pude guardar la nota: %v", err)
	}
	if err := repo.BorrarNota(ctx, jid, nota.ID); err != nil {
		t.Fatalf("no pude borrar la nota: %v", err)
	}
	hasta := time.Now().Add(time.Hour)
	if err := repo.Posponer(ctx, jid, &hasta); err != nil {
		t.Fatalf("no pude posponer: %v", err)
	}
	if err := repo.Pausar(ctx, jid, duenoDePrueba, true, "respondo yo"); err != nil {
		t.Fatalf("no pude pausar: %v", err)
	}

	detalle, err = repo.PorJID(ctx, jid)
	if err != nil {
		t.Fatalf("no pude releer el detalle: %v", err)
	}
	if detalle.NoLeidos != 0 || detalle.Estado != "pendiente" || !detalle.Fijada || !detalle.Pausado || detalle.PospuestoHasta == nil {
		t.Fatalf("los cambios no quedaron guardados: %+v", detalle)
	}
	if len(detalle.Etiquetas) != 2 || detalle.Etiquetas[0] != "Mayorista" || detalle.Etiquetas[1] != "lima" {
		t.Fatalf("las etiquetas no quedaron guardadas: %+v", detalle.Etiquetas)
	}
}
