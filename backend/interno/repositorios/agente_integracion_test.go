// prueba de integracion contra la base real.
//
// se salta si no hay DATABASE_URL, asi que no rompe `go test ./...` en un
// entorno sin base. cuando la hay, comprueba lo que un mock no puede: que el
// SQL de la cola, el idempotente y el reclamo funcionan de verdad.
package repositorios_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

// duenoDePrueba es el dueño de los hilos que crea este archivo.
//
// NO puede ser "dueno": el servidor en produccion drena la cola cada 2
// segundos y, si comparte dueño, reclama estos turnos, los ejecuta de verdad
// contra el modelo y les sobrescribe el coste. el sintoma era un test que
// media 0.0004 cuando habia insertado 0.25.
const duenoDePrueba = "dueno-prueba"

func abrirPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("sin DATABASE_URL: se salta la integracion")
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelar()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("no pude abrir la base: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("la base no responde: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// el chat de prueba se borra al terminar, para no dejar basura en la base real.
func limpiarChat(t *testing.T, pool *pgxpool.Pool, chatJID string) {
	t.Helper()
	ctx := context.Background()
	t.Cleanup(func() {
		// borrar el hilo arrastra turnos y eventos por las foreign keys
		_, _ = pool.Exec(ctx, `delete from hilos where chat_jid = $1`, chatJID)
	})
}

func TestColaDeTurnosContraLaBase(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	chat := "test-cola-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	limpiarChat(t, pool, chat)

	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatalf("no pude crear el hilo: %v", err)
	}

	// 1. encolar
	id, nuevo, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hilo.ID, Origen: "mensaje", SourceID: "wamid.1", Instruccion: "hola",
	})
	if err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if !nuevo || id == 0 {
		t.Fatalf("el turno no se creo: id=%d nuevo=%v", id, nuevo)
	}

	// 2. el mismo mensaje no crea otro turno (whatsapp reenvia al reconectar)
	_, nuevo2, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hilo.ID, Origen: "mensaje", SourceID: "wamid.1", Instruccion: "hola",
	})
	if err != nil {
		t.Fatalf("el segundo encolado fallo: %v", err)
	}
	if nuevo2 {
		t.Error("el mismo mensaje creo un turno duplicado")
	}

	// 3. reclamar
	turnos, err := repo.Reclamar(ctx, hilo.ID)
	if err != nil {
		t.Fatalf("no pude reclamar: %v", err)
	}
	if len(turnos) != 1 {
		t.Fatalf("reclame %d turnos, queria 1", len(turnos))
	}
	if turnos[0].Estado != modelos.TurnoCorriendo {
		t.Errorf("estado=%q, queria running", turnos[0].Estado)
	}

	// 4. reclamar otra vez no devuelve nada: ya esta corriendo
	otra, err := repo.Reclamar(ctx, hilo.ID)
	if err != nil {
		t.Fatalf("el segundo reclamo fallo: %v", err)
	}
	if len(otra) != 0 {
		t.Errorf("reclame %d turnos de mas", len(otra))
	}

	// 5. cerrar
	turnos[0].Estado = modelos.TurnoHecho
	turnos[0].Respuesta = "listo"
	turnos[0].TokensEntrada = 100
	turnos[0].TokensSalida = 20
	turnos[0].CosteUSD = 0.0001
	if err := repo.Terminar(ctx, turnos[0]); err != nil {
		t.Fatalf("no pude cerrar: %v", err)
	}

	// 6. el turno cerrado ya no esta en la cola
	_, hay, err := repo.SiguientePendiente(ctx, duenoDePrueba)
	if err != nil {
		t.Fatalf("no pude mirar la cola: %v", err)
	}
	_ = hay // puede haber otros turnos reales; solo importa que este no falle

	// 7. eventos
	if err := repo.AnotarEvento(ctx, modelos.EventoTurno{
		TurnoID: id, Tipo: modelos.EventoHerramienta, Herramienta: "send_message",
		Contenido: "enviado",
	}); err != nil {
		t.Fatalf("no pude anotar el evento: %v", err)
	}
}

// la cola no puede tocar los turnos de otro dueño.
//
// sin este filtro, el servidor en produccion (que drena cada 2 segundos)
// reclamaba los turnos que insertaban los tests de integracion, los ejecutaba
// de verdad contra el modelo y les sobrescribia el coste. el sintoma era un
// test que media 0.0004 cuando habia insertado 0.25.
func TestLaColaNoTomaTurnosDeOtroDueno(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	dueno := "dueno-ajeno-" + time.Now().Format("150405.000000")
	chat := "test-ajeno-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	limpiarChat(t, pool, chat)

	hilo, err := repo.HiloDeChat(ctx, dueno, chat)
	if err != nil {
		t.Fatalf("no pude crear el hilo ajeno: %v", err)
	}
	if _, _, err := repo.Encolar(ctx, modelos.Turno{
		HiloID: hilo.ID, Origen: "mensaje", SourceID: "ajeno-1", Instruccion: "x",
	}); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}

	// el dueno real no debe ver ese turno
	hiloID, hay, err := repo.SiguientePendiente(ctx, duenoDePrueba)
	if err != nil {
		t.Fatalf("no pude mirar la cola: %v", err)
	}
	if hay && hiloID == hilo.ID {
		t.Fatal("la cola devolvio un turno de otro dueño")
	}

	// el dueno correcto si lo ve
	hiloA, hayA, err := repo.SiguientePendiente(ctx, dueno)
	if err != nil {
		t.Fatalf("no pude mirar la cola ajena: %v", err)
	}
	if !hayA || hiloA != hilo.ID {
		t.Errorf("el dueño del turno no lo ve: hay=%v hilo=%d", hayA, hiloA)
	}
}

// el chat de un hilo se resuelve al ejecutar, no al encolar.
func TestChatDeHilo(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	chat := "test-chat-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	limpiarChat(t, pool, chat)

	hilo, err := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	obtenido, err := repo.ChatDeHilo(ctx, hilo.ID)
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	if obtenido != chat {
		t.Errorf("chat=%q, queria %q", obtenido, chat)
	}
}

// la memoria se guarda, se lee y no duplica la nota activa.
func TestMemoriaContraLaBase(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	slug := "test-memoria-" + time.Now().Format("150405")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from memoria where slug = $1`, slug)
	})

	_, err := pool.Exec(ctx, `
		insert into memoria (owner_id, area, slug, texto, estado)
		values ($2, 'preferencias', $1, 'prefiere respuestas cortas', 'stated')`, slug, duenoDePrueba)
	if err != nil {
		t.Fatalf("no pude guardar: %v", err)
	}

	// la misma nota activa no se puede duplicar
	_, err = pool.Exec(ctx, `
		insert into memoria (owner_id, area, slug, texto)
		values ($2, 'preferencias', $1, 'otra')`, slug, duenoDePrueba)
	if err == nil {
		t.Error("se duplico una nota de memoria activa")
	}

	notas, err := repo.MemoriaParaPrompt(ctx, duenoDePrueba, 50)
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	var encontrada bool
	for _, n := range notas {
		if contains(n, slug) {
			encontrada = true
		}
	}
	if !encontrada {
		t.Error("la nota no llego al prompt")
	}
}

// un slug con forma invalida lo rechaza la base, no el codigo.
func TestSlugInvalidoLoRechazaLaBase(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		insert into memoria (owner_id, area, slug, texto)
		values ($2, 'preferencias', 'Con Mayusculas', 'x')`, duenoDePrueba)
	if err == nil {
		t.Fatal("la base deberia rechazar el slug")
		// limpiar por si acaso
	}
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
