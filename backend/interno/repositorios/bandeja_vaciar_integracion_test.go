package repositorios_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"ros/backend/interno/repositorios"
)

// Vaciar deja la bandeja a cero sin perder las recusas. Esta prueba borra
// TODA la base, así que solo corre donde el nombre de la base diga test:
// nunca contra los datos de verdad.
func TestVaciarDejaLaBandejaEnCero(t *testing.T) {
	if !strings.Contains(strings.ToLower(os.Getenv("DATABASE_URL")), "test") {
		t.Skip("vaciar borra toda la base: solo contra una base de pruebas")
	}
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoBandeja(pool)
	ctx := context.Background()

	// semilla: dos contactos, uno con recusa; mensajes, notas, casos y tarea
	cliente := "51900000002@s.whatsapp.net"
	recusado := "51900000003@s.whatsapp.net"
	_, err := pool.Exec(ctx, `insert into contacts (jid, num, nombre) values ($1, '+51900000002', 'Cliente Vaciar'), ($2, '+51900000003', 'Recusado') on conflict (jid) do update set nombre = excluded.nombre`, cliente, recusado)
	if err != nil {
		t.Fatalf("semilla contactos: %v", err)
	}
	_, err = pool.Exec(ctx, `update contacts set recusa_marketing = now() where jid = $1`, recusado)
	if err != nil {
		t.Fatalf("semilla recusa: %v", err)
	}
	if err := repo.Asegurar(ctx, cliente); err != nil {
		t.Fatalf("semilla conversacion: %v", err)
	}
	if _, err := pool.Exec(ctx, `insert into messages (msg_id, chat_jid, sender_jid, from_me, ts, kind, texto) values ('vaciar-1', $1, $1, false, now(), 'texto', 'hola')`, cliente); err != nil {
		t.Fatalf("semilla mensaje: %v", err)
	}
	if _, err := pool.Exec(ctx, `insert into notas_conversacion (chat_jid, autor, texto) values ($1, 'dueno', 'nota de prueba')`, cliente); err != nil {
		t.Fatalf("semilla nota: %v", err)
	}
	if _, err := pool.Exec(ctx, `insert into tareas (titulo, chat_jid) values ('Tarea de la bandeja', $1)`, cliente); err != nil {
		t.Fatalf("semilla tarea: %v", err)
	}

	resumen, err := repo.Vaciar(ctx, true)
	if err != nil {
		t.Fatalf("vaciar fallo: %v", err)
	}
	if resumen.Mensajes < 1 || resumen.Conversaciones < 1 || resumen.Tareas < 1 {
		t.Errorf("el resumen no cuenta lo borrado: %+v", resumen)
	}
	var cuentas int
	for _, tabla := range []string{"messages", "conversations", "notas_conversacion"} {
		if err := pool.QueryRow(ctx, `select count(*) from `+tabla).Scan(&cuentas); err != nil {
			t.Fatalf("contar %s: %v", tabla, err)
		}
		if cuentas != 0 {
			t.Errorf("%s no quedó vacía: %d filas", tabla, cuentas)
		}
	}
	if err := pool.QueryRow(ctx, `select count(*) from contacts where jid = $1`, cliente).Scan(&cuentas); err != nil {
		t.Fatal(err)
	}
	if cuentas != 0 {
		t.Error("el contacto sin recusa debió borrarse")
	}
	if err := pool.QueryRow(ctx, `select count(*) from contacts where jid = $1`, recusado).Scan(&cuentas); err != nil {
		t.Fatal(err)
	}
	if cuentas != 1 {
		t.Error("el contacto con recusa debe sobrevivir a la limpieza")
	}
	// dejar la base de pruebas lo más limpia posible (a otros tests les toca recrear)
	_, _ = pool.Exec(ctx, `delete from contacts where jid = $1`, recusado)
}
