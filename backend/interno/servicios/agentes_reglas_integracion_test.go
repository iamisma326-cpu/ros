package servicios

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Las reglas de los agentes de punta a punta contra Postgres: un mensaje que
// entra activa al agente de sus disparadores, y el handoff deja la
// conversación en manos de una persona sin levantar un turno.
//
// Lo que se comprueba no es que el código compile, sino que la fila de
// `conversations` quede con el agente correcto y que la IA se calle de verdad.

var (
	migracionesReglas sync.Once
	errorReglas       error
)

func poolDeReglas(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("sin DATABASE_URL: se salta la integración")
	}
	pool, err := repositorios.AbrirPool(context.Background(), url)
	if err != nil {
		t.Skipf("no pude abrir la base: %v", err)
	}
	t.Cleanup(pool.Close)
	migracionesReglas.Do(func() {
		errorReglas = repositorios.Aplicar(context.Background(), pool)
	})
	if errorReglas != nil {
		t.Fatalf("no pude aplicar las migraciones: %v", errorReglas)
	}
	return pool
}

// montarReglas deja un servicio de turnos con las reglas conectadas de
// verdad: el servicio de agentes, el registro de mensajes y el pausador.
func montarReglas(t *testing.T) (*ServicioTurnos, *ServicioAgentes, *transporteQueApistaAvisos, string, *repositorios.RepoAgentes, *ServicioCasos) {
	t.Helper()
	pool := poolDeReglas(t)
	owner := "prueba-reglas-" + uuid.NewString()

	repo := repositorios.NuevoRepoAgentes(pool)
	agentes := NuevoServicioAgentes(repo, owner)
	casos := NuevoServicioCasos(repositorios.NuevoRepoCasos(pool), owner)
	wa := &transporteQueApistaAvisos{}
	turnos := &ServicioTurnos{
		Repo:     repositorios.NuevoRepoAgente(pool),
		WA:       wa,
		Agentes:  agentes,
		Mensajes: repositorios.NuevoRepoMensajes(pool),
		Pausador: repositorios.NuevoRepoBandeja(pool),
		Casos:    casos,
		OwnerID:  owner,
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `delete from agentes where owner_id = $1`, owner)
		_, _ = pool.Exec(ctx, `delete from hilos where owner_id = $1`, owner)
		_, _ = pool.Exec(ctx, `delete from messages where chat_jid like 'reglas-%'`)
		_, _ = pool.Exec(ctx, `delete from conversations where chat_jid like 'reglas-%'`)
		_, _ = pool.Exec(ctx, `delete from casos where chat_jid like 'reglas-%'`)
	})
	return turnos, agentes, wa, owner, repo, casos
}

// agenteCon arma un agente con una versión publicada y lo devuelve.
func agenteCon(t *testing.T, agentes *ServicioAgentes, nombre string,
	disparadores, handoff map[string]any) modelos.Agente {
	t.Helper()
	ctx := context.Background()
	agente, err := agentes.Crear(ctx, nombre, "", "")
	if err != nil {
		t.Fatalf("no pude crear %q: %v", nombre, err)
	}
	version, err := agentes.GuardarVersion(ctx, agente.ID, VersionNueva{
		Prompt:       "Eres " + nombre + ".",
		Disparadores: disparadores,
		Handoff:      handoff,
	})
	if err != nil {
		t.Fatalf("no pude guardar la versión de %q: %v", nombre, err)
	}
	if _, err := agentes.Publicar(ctx, agente.ID, version.ID); err != nil {
		t.Fatalf("no pude publicar %q: %v", nombre, err)
	}
	return agente
}

func agenteDeLaConversacion(t *testing.T, agentes *ServicioAgentes, chatJID string) int64 {
	t.Helper()
	perfil, err := agentes.PerfilDeConversacion(context.Background(), chatJID)
	if err != nil {
		t.Fatalf("no pude leer el perfil de la conversación: %v", err)
	}
	if perfil == nil {
		return 0
	}
	return perfil.AgenteID
}

func TestElDisparadorAsignaElAgenteQueCorresponde(t *testing.T) {
	turnos, agentes, _, _, _, _ := montarReglas(t)
	ctx := context.Background()

	ventas := agenteCon(t, agentes, "Ventas", map[string]any{
		"palabrasClave": []any{"precio", "catálogo"},
	}, nil)
	agenteCon(t, agentes, "Soporte", map[string]any{
		"palabrasClave": []any{"no funciona"},
	}, nil)

	chat := "reglas-precio@s.whatsapp.net"
	if _, err := turnos.EncolarMensaje(ctx, chat, "m1", "Hola, ¿cuál es el precio del plan?"); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}

	if got := agenteDeLaConversacion(t, agentes, chat); got != ventas.ID {
		t.Fatalf("la conversación quedó con el agente %d, esperaba el de ventas (%d)", got, ventas.ID)
	}
}

func TestElDisparadorEntiendeTildesYMayusculas(t *testing.T) {
	turnos, agentes, _, _, _, _ := montarReglas(t)
	ctx := context.Background()

	ventas := agenteCon(t, agentes, "Ventas", map[string]any{
		"palabrasClave": []any{"catálogo"},
	}, nil)

	chat := "reglas-tildes@s.whatsapp.net"
	if _, err := turnos.EncolarMensaje(ctx, chat, "m1", "Mándame el CATALOGO, por favor"); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if got := agenteDeLaConversacion(t, agentes, chat); got != ventas.ID {
		t.Fatalf("«CATALOGO» debería activar al de ventas: quedó %d", got)
	}
}

func TestUnAgenteAsignadoAManoNoSePisa(t *testing.T) {
	turnos, agentes, _, _, _, _ := montarReglas(t)
	ctx := context.Background()

	ventas := agenteCon(t, agentes, "Ventas", map[string]any{
		"palabrasClave": []any{"precio"},
	}, nil)
	soporte := agenteCon(t, agentes, "Soporte", nil, nil)

	chat := "reglas-asignado@s.whatsapp.net"
	if err := agentes.Asignar(ctx, chat, soporte.ID); err != nil {
		t.Fatalf("no pude asignar a mano: %v", err)
	}
	if _, err := turnos.EncolarMensaje(ctx, chat, "m1", "necesito el precio"); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}

	if got := agenteDeLaConversacion(t, agentes, chat); got != soporte.ID {
		t.Fatalf("el disparador pisó una asignación a mano: quedó %d, esperaba %d (ventas = %d)",
			got, soporte.ID, ventas.ID)
	}
}

func TestElHandoffAvisaYDejaLaIAPausada(t *testing.T) {
	turnos, agentes, wa, _, _, casos := montarReglas(t)
	ctx := context.Background()

	agente := agenteCon(t, agentes, "Ventas", nil, map[string]any{
		"palabrasClave": []any{"hablar con alguien", "humano"},
		"mensaje":       "Te paso con una persona que te oriente.",
		"pausarIA":      true,
	})
	chat := "reglas-handoff@s.whatsapp.net"
	if err := agentes.Asignar(ctx, chat, agente.ID); err != nil {
		t.Fatalf("no pude asignar: %v", err)
	}

	nuevo, err := turnos.EncolarMensaje(ctx, chat, "m1", "Quiero hablar con alguien, por favor")
	if err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if nuevo {
		t.Fatal("el traspaso no debería levantar un turno")
	}

	if len(wa.enviados) != 1 {
		t.Fatalf("esperaba el aviso del traspaso y hubo %d envíos", len(wa.enviados))
	}
	if wa.enviados[0] != chat+"|Te paso con una persona que te oriente." {
		t.Fatalf("el aviso salió como %q", wa.enviados[0])
	}

	hilo, err := turnos.Repo.HiloDeChat(ctx, turnos.OwnerID, chat)
	if err != nil {
		t.Fatalf("no pude leer el hilo: %v", err)
	}
	if !hilo.Pausado {
		t.Fatal("el hilo debería quedar pausado: si no, el agente sigue contestando")
	}
	enviados, err := turnos.Repo.TurnosDelHilo(ctx, hilo.ID, 10)
	if err != nil {
		t.Fatalf("no pude leer los turnos: %v", err)
	}
	if len(enviados) != 0 {
		t.Fatalf("no debería haber turnos en el hilo y hay %d", len(enviados))
	}

	// y el traspaso tiene que dejar un caso: un chat pausado sin caso es un
	// chat que nadie sabe que existe.
	abiertos, err := casos.Listar(ctx, modelos.CasoAbierto, 10)
	if err != nil {
		t.Fatalf("no pude leer los casos: %v", err)
	}
	if len(abiertos) != 1 || abiertos[0].Motivo != modelos.MotivoPidioPersona {
		t.Fatalf("el traspaso tenía que dejar un caso por «pidió una persona»: %+v", abiertos)
	}
}

func TestElHandoffSinPausaNoCallaElChat(t *testing.T) {
	turnos, agentes, wa, _, _, _ := montarReglas(t)
	ctx := context.Background()

	agente := agenteCon(t, agentes, "Ventas", nil, map[string]any{
		"palabrasClave": []any{"humano"},
		"mensaje":       "Enseguida te atiende alguien.",
		"pausarIA":      false,
	})
	chat := "reglas-aviso@s.whatsapp.net"
	if err := agentes.Asignar(ctx, chat, agente.ID); err != nil {
		t.Fatalf("no pude asignar: %v", err)
	}

	if _, err := turnos.EncolarMensaje(ctx, chat, "m1", "quiero un humano"); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if len(wa.enviados) != 1 {
		t.Fatalf("esperaba el aviso y hubo %d envíos", len(wa.enviados))
	}
	hilo, err := turnos.Repo.HiloDeChat(ctx, turnos.OwnerID, chat)
	if err != nil {
		t.Fatalf("no pude leer el hilo: %v", err)
	}
	if hilo.Pausado {
		t.Fatal("sin «pausarIA» la conversación no debería quedar callada")
	}
}

func TestUnMensajeNormalNoTraspasaNiCambiaDeAgente(t *testing.T) {
	turnos, agentes, wa, _, _, _ := montarReglas(t)
	ctx := context.Background()

	agente := agenteCon(t, agentes, "Ventas", map[string]any{
		"palabrasClave": []any{"precio"},
	}, map[string]any{
		"palabrasClave": []any{"humano"},
		"mensaje":       "Te paso.",
		"pausarIA":      true,
	})
	chat := "reglas-normal@s.whatsapp.net"
	if err := agentes.Asignar(ctx, chat, agente.ID); err != nil {
		t.Fatalf("no pude asignar: %v", err)
	}

	nuevo, err := turnos.EncolarMensaje(ctx, chat, "m1", "¿Me pasas el precio del plan?")
	if err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if !nuevo {
		t.Fatal("un mensaje normal sí tiene que levantar un turno")
	}
	if len(wa.enviados) != 0 {
		t.Fatalf("nadie pidió una persona y se envió %d mensajes", len(wa.enviados))
	}
	if got := agenteDeLaConversacion(t, agentes, chat); got != agente.ID {
		t.Fatalf("el agente cambió sin motivo: %d", got)
	}
}

func TestLaReglaDelEnrutadorMandaSobreElDisparador(t *testing.T) {
	turnos, agentes, _, owner, repo, _ := montarReglas(t)
	ctx := context.Background()

	// un agente que se activaría solo con «precio»…
	ventas := agenteCon(t, agentes, "Ventas", map[string]any{
		"palabrasClave": []any{"precio"},
	}, nil)
	// …y una regla explícita que dice que «precio» es de facturación.
	cobros := agenteCon(t, agentes, "Cobros", nil, nil)

	enrutador, err := repo.CrearEnrutador(ctx, modelos.Enrutador{
		OwnerID: owner, Nombre: "Principal", Activo: true,
	})
	if err != nil {
		t.Fatalf("no pude crear el enrutador: %v", err)
	}
	idCobros := cobros.ID
	if _, err := repo.CrearRegla(ctx, modelos.ReglaDeEnrutador{
		EnrutadorID: enrutador.ID, Prioridad: 10, AgenteID: &idCobros,
		PalabrasClave: []string{"precio"},
	}); err != nil {
		t.Fatalf("no pude crear la regla: %v", err)
	}

	chat := "reglas-enrutador@s.whatsapp.net"
	if _, err := turnos.EncolarMensaje(ctx, chat, "m1", "¿cuál es el precio?"); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if got := agenteDeLaConversacion(t, agentes, chat); got != cobros.ID {
		t.Fatalf("la regla tenía que ganar: quedó %d, esperaba cobros (%d), ventas es %d",
			got, cobros.ID, ventas.ID)
	}
}

func TestUnaReglaPuedeMandarLaConversacionAUnaPersona(t *testing.T) {
	turnos, agentes, wa, owner, repo, casos := montarReglas(t)
	ctx := context.Background()

	ventas := agenteCon(t, agentes, "Ventas", nil, nil)
	enrutador, err := repo.CrearEnrutador(ctx, modelos.Enrutador{
		OwnerID: owner, Nombre: "Escalado", Activo: true,
	})
	if err != nil {
		t.Fatalf("no pude crear el enrutador: %v", err)
	}
	if _, err := repo.CrearRegla(ctx, modelos.ReglaDeEnrutador{
		EnrutadorID: enrutador.ID, Prioridad: 5, Pausar: true,
		PalabrasClave: []string{"queja"},
	}); err != nil {
		t.Fatalf("no pude crear la regla: %v", err)
	}

	chat := "reglas-pausa@s.whatsapp.net"
	if err := agentes.Asignar(ctx, chat, ventas.ID); err != nil {
		t.Fatalf("no pude asignar: %v", err)
	}

	nuevo, err := turnos.EncolarMensaje(ctx, chat, "m1", "quiero poner una queja")
	if err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if nuevo {
		t.Fatal("una regla «a una persona» no debería levantar un turno")
	}
	if len(wa.enviados) != 0 {
		t.Fatalf("la regla no manda mensaje, y se enviaron %d", len(wa.enviados))
	}
	hilo, err := turnos.Repo.HiloDeChat(ctx, owner, chat)
	if err != nil {
		t.Fatalf("no pude leer el hilo: %v", err)
	}
	if !hilo.Pausado {
		t.Fatal("la conversación tiene que quedar en la bandeja, sin IA")
	}
	abiertos, err := casos.Listar(ctx, modelos.CasoAbierto, 10)
	if err != nil {
		t.Fatalf("no pude leer los casos: %v", err)
	}
	if len(abiertos) != 1 || abiertos[0].Motivo != modelos.MotivoRegla {
		t.Fatalf("una regla de pausa tiene que dejar un caso: %+v", abiertos)
	}
}

func TestElAgenteDeCaidaAtiendeLoQueNoEncaja(t *testing.T) {
	turnos, agentes, _, owner, repo, _ := montarReglas(t)
	ctx := context.Background()

	caida := agenteCon(t, agentes, "General", nil, nil)
	if _, err := repo.CrearEnrutador(ctx, modelos.Enrutador{
		OwnerID: owner, Nombre: "Con caída", Activo: true, FallbackAgenteID: &caida.ID,
	}); err != nil {
		t.Fatalf("no pude crear el enrutador: %v", err)
	}

	chat := "reglas-caida@s.whatsapp.net"
	if _, err := turnos.EncolarMensaje(ctx, chat, "m1", "hola, buenas tardes"); err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if got := agenteDeLaConversacion(t, agentes, chat); got != caida.ID {
		t.Fatalf("lo que no encaja tiene que ir al agente de caída: quedó %d", got)
	}
}
