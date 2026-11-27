package servicios

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Los casos de punta a punta contra Postgres: el traspaso deja uno abierto,
// responder manda y anota, y resolver puede devolver el chat a la IA.

func montarCasos(t *testing.T) (*ServicioCasos, *transporteQueApistaAvisos, *pgxpool.Pool, string) {
	t.Helper()
	pool := poolDeReglas(t)
	owner := "prueba-casos-" + uuid.NewString()
	wa := &transporteQueApistaAvisos{}

	casos := NuevoServicioCasos(repositorios.NuevoRepoCasos(pool), owner)
	casos.WA = wa
	casos.Mensajes = repositorios.NuevoRepoMensajes(pool)
	casos.Pausador = repositorios.NuevoRepoBandeja(pool)

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `delete from casos where owner_id = $1`, owner)
		_, _ = pool.Exec(ctx, `delete from hilos where owner_id = $1`, owner)
		_, _ = pool.Exec(ctx, `delete from conversations where chat_jid like 'casos-%'`)
		_, _ = pool.Exec(ctx, `delete from messages where chat_jid like 'casos-%'`)
	})
	return casos, wa, pool, owner
}

func TestElTraspasoAbreUnCasoYResponderLoAnota(t *testing.T) {
	casos, wa, _, _ := montarCasos(t)
	ctx := context.Background()
	chat := "casos-1@s.whatsapp.net"

	if err := casos.AbrirPorTraspaso(ctx, chat, modelos.MotivoPidioPersona, "pidió una persona", 0); err != nil {
		t.Fatalf("no pude abrir el caso: %v", err)
	}
	lista, err := casos.Listar(ctx, modelos.CasoAbierto, 10)
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperaba un caso abierto y hay %d", len(lista))
	}
	caso := lista[0]
	if caso.Motivo != modelos.MotivoPidioPersona {
		t.Errorf("el motivo quedó %q", caso.Motivo)
	}

	// abrir otra vez no duplica: es el mismo caso
	if err := casos.AbrirPorTraspaso(ctx, chat, modelos.MotivoPidioPersona, "otra vez", 0); err != nil {
		t.Fatalf("no pude reabrir: %v", err)
	}
	if lista, _ := casos.Listar(ctx, "", 10); len(lista) != 1 {
		t.Fatalf("un chat no puede tener dos casos abiertos y hay %d", len(lista))
	}

	actualizado, err := casos.Responder(ctx, caso.ID, "Te llamo en 5 minutos.")
	if err != nil {
		t.Fatalf("no pude responder: %v", err)
	}
	if actualizado.Estado != modelos.CasoEnCurso {
		t.Errorf("responder tiene que dejar el caso en curso, quedó %q", actualizado.Estado)
	}
	if len(wa.enviados) != 1 || wa.enviados[0] != chat+"|Te llamo en 5 minutos." {
		t.Fatalf("el mensaje no salió: %v", wa.enviados)
	}

	_, mensajes, err := casos.Detalle(ctx, caso.ID)
	if err != nil {
		t.Fatalf("no pude leer el detalle: %v", err)
	}
	hayRespuesta := false
	for _, m := range mensajes {
		if m.Autor == "persona" && m.Texto == "Te llamo en 5 minutos." {
			hayRespuesta = true
		}
	}
	if !hayRespuesta {
		t.Fatalf("la respuesta no quedó anotada: %+v", mensajes)
	}

	if _, err := casos.Responder(ctx, caso.ID, "   "); err == nil {
		t.Fatal("una respuesta vacía no se manda")
	}
	if len(wa.enviados) != 1 {
		t.Errorf("se envió algo vacío: %v", wa.enviados)
	}
}

func TestResolverPuedeDevolverElChatALaIA(t *testing.T) {
	casos, _, pool, owner := montarCasos(t)
	ctx := context.Background()
	bandeja := repositorios.NuevoRepoBandeja(pool)
	hilos := repositorios.NuevoRepoAgente(pool)
	chat := "casos-2@s.whatsapp.net"

	if err := bandeja.Pausar(ctx, chat, owner, true, "traspaso"); err != nil {
		t.Fatalf("no pude pausar: %v", err)
	}
	if err := casos.AbrirPorTraspaso(ctx, chat, modelos.MotivoPidioPersona, "", 0); err != nil {
		t.Fatalf("no pude abrir el caso: %v", err)
	}
	lista, err := casos.Listar(ctx, "", 10)
	if err != nil || len(lista) != 1 {
		t.Fatalf("esperaba el caso abierto: %v %d", err, len(lista))
	}

	resuelto, err := casos.Resolver(ctx, lista[0].ID, "se resolvió por teléfono", true)
	if err != nil {
		t.Fatalf("no pude resolver: %v", err)
	}
	if resuelto.Estado != modelos.CasoResuelto {
		t.Errorf("el caso quedó %q", resuelto.Estado)
	}
	if resuelto.ResueltoEn == nil {
		t.Error("resolver tiene que sellar la fecha")
	}

	hilo, err := hilos.HiloDeChat(ctx, owner, chat)
	if err != nil {
		t.Fatalf("no pude leer el hilo: %v", err)
	}
	if hilo.Pausado {
		t.Fatal("con reactivarIa la conversación tiene que volver a la IA")
	}

	contadores, err := casos.Contar(ctx)
	if err != nil {
		t.Fatalf("no pude contar: %v", err)
	}
	if contadores[modelos.CasoResuelto] != 1 {
		t.Errorf("los contadores quedaron %v", contadores)
	}
}

func TestResolverSinReactivarDejaElChatCallado(t *testing.T) {
	casos, _, pool, owner := montarCasos(t)
	ctx := context.Background()
	bandeja := repositorios.NuevoRepoBandeja(pool)
	hilos := repositorios.NuevoRepoAgente(pool)
	chat := "casos-3@s.whatsapp.net"

	if err := bandeja.Pausar(ctx, chat, owner, true, "traspaso"); err != nil {
		t.Fatalf("no pude pausar: %v", err)
	}
	if err := casos.AbrirPorTraspaso(ctx, chat, modelos.MotivoRegla, "regla", 0); err != nil {
		t.Fatalf("no pude abrir el caso: %v", err)
	}
	lista, _ := casos.Listar(ctx, "", 10)
	if _, err := casos.Resolver(ctx, lista[0].ID, "listo", false); err != nil {
		t.Fatalf("no pude resolver: %v", err)
	}

	hilo, err := hilos.HiloDeChat(ctx, owner, chat)
	if err != nil {
		t.Fatalf("no pude leer el hilo: %v", err)
	}
	if !hilo.Pausado {
		t.Fatal("cerrar un caso no es lo mismo que devolverle el chat a la IA")
	}
}
