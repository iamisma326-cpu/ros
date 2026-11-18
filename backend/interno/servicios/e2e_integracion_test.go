// el recorrido completo contra la base real: un mensaje encola un turno, el
// agente lo reclama, piensa con un modelo falso y responde.
//
// es la prueba que importa: cada pieza por separado puede pasar y el conjunto
// no funcionar.
package servicios_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/canal"
	"ros/backend/interno/herramientas"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// --- dobles ---

// llmGuionizado responde con lo que le digan, en orden.
type llmGuionizado struct {
	mu         sync.Mutex
	respuestas []servicios.RespuestaLLM
	vuelta     int
	prompts    []string
	// mensajes es lo que vio el modelo en cada vuelta: sirve para mirar el
	// resultado de una herramienta sin depender de la traza del turno
	mensajes [][]servicios.MensajeLLM
	// definiciones es la lista de herramientas que se le ofrecieron
	definiciones []servicios.DefinicionHerramienta
}

func (l *llmGuionizado) Completar(_ context.Context, mensajes []servicios.MensajeLLM, definiciones []servicios.DefinicionHerramienta) (servicios.RespuestaLLM, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.mensajes = append(l.mensajes, append([]servicios.MensajeLLM(nil), mensajes...))
	if len(definiciones) > 0 {
		l.definiciones = definiciones
	}

	// el primer mensaje es el system prompt
	if len(mensajes) > 0 && mensajes[0].Rol == "system" {
		l.prompts = append(l.prompts, mensajes[0].Contenido)
	}
	if l.vuelta >= len(l.respuestas) {
		return servicios.RespuestaLLM{Texto: "fin"}, nil
	}
	r := l.respuestas[l.vuelta]
	l.vuelta++
	return r, nil
}

// waFalso apunta lo que se envia.
type waFalso struct {
	mu     sync.Mutex
	textos []string
}

func (w *waFalso) Arrancar(context.Context) error                     { return nil }
func (w *waFalso) Detener(context.Context) error                      { return nil }
func (w *waFalso) Eventos() <-chan canal.Evento                       { return nil }
func (w *waFalso) Estado() canal.Estado                               { return canal.Estado{} }
func (w *waFalso) NombreChat(context.Context, string) (string, error) { return "", nil }
func (w *waFalso) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
func (w *waFalso) Reaccionar(context.Context, string, string, string) error { return nil }

func (w *waFalso) Enviar(_ context.Context, _ string, texto string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.textos = append(w.textos, texto)
	return "wamid.resp", nil
}

func (w *waFalso) enviados() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.textos...)
}

// duenoDePrueba es el dueño de los hilos que crea este archivo.
//
// NO puede ser duenoDePrueba: el servidor en produccion drena la cola cada 2
// segundos y, si comparte dueño, reclama estos turnos, los ejecuta de verdad
// contra el modelo y les sobrescribe el coste.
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

// TestTurnoDePuntaAPunta es el recorrido real: encolar, reclamar, pensar,
// ejecutar send_message y cerrar.
func TestTurnoDePuntaAPunta(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-e2e-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
	})

	repo := repositorios.NuevoRepoAgente(pool)

	// el modelo: primera vuelta pide send_message, segunda se calla
	llm := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{
			Llamadas: []servicios.LlamadaHerramienta{{
				ID: "c1", Nombre: "send_message",
				Argumentos: `{"texto":"hola desde el agente"}`,
			}},
			Motivo: "tool_calls", TokensEntrada: 120, TokensSalida: 15,
		},
		{Texto: "", Motivo: "stop", TokensEntrada: 130, TokensSalida: 5},
	}}

	wa := &waFalso{}
	registrar := herramientas.RegistrarParaTurno(t.TempDir())

	turnos := &servicios.ServicioTurnos{
		Repo:    repo,
		WA:      wa,
		OwnerID: duenoDePrueba,
		Armar: func() *servicios.Agente {
			return &servicios.Agente{
				LLM:           llm,
				Repo:          repo,
				Registrar:     registrar,
				LimiteVueltas: 5,
			}
		},
	}

	// 1. encolar
	nuevo, err := turnos.EncolarMensaje(ctx, chat, "wamid.e2e", "hola agente")
	if err != nil {
		t.Fatalf("no pude encolar: %v", err)
	}
	if !nuevo {
		t.Fatal("el turno no se creo")
	}

	// 2. reclamar y ejecutar, como hace drenar
	hiloID, hay, err := repo.SiguientePendiente(ctx, duenoDePrueba)
	if err != nil || !hay {
		t.Fatalf("no hay nada en la cola: %v", err)
	}
	reclamados, err := repo.Reclamar(ctx, hiloID)
	if err != nil {
		t.Fatalf("no pude reclamar: %v", err)
	}
	if len(reclamados) == 0 {
		t.Fatal("no reclame nada")
	}

	agente := turnos.Armar()
	res, err := agente.Ejecutar(ctx, servicios.EntradaAgente{
		TurnoID:     reclamados[0].ID,
		ChatJID:     chat,
		Instruccion: reclamados[0].Instruccion,
	}, wa)
	if err != nil {
		t.Fatalf("el turno fallo: %v", err)
	}

	// 3. el mensaje salio por whatsapp
	enviados := wa.enviados()
	if len(enviados) != 1 || enviados[0] != "hola desde el agente" {
		t.Fatalf("enviados=%v", enviados)
	}
	if res.Respuesta != "hola desde el agente" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
	if res.Vueltas != 2 {
		t.Errorf("vueltas=%d, queria 2", res.Vueltas)
	}

	// 4. cerrar y comprobar que quedo guardado
	reclamados[0].Estado = "done"
	reclamados[0].Respuesta = res.Respuesta
	reclamados[0].TokensEntrada = res.TokensEntrada
	reclamados[0].TokensSalida = res.TokensSalida
	if err := repo.Terminar(ctx, reclamados[0]); err != nil {
		t.Fatalf("no pude cerrar: %v", err)
	}

	// 5. la traza quedo: hubo una llamada a send_message
	var eventos int
	if err := pool.QueryRow(ctx, `
		select count(*) from eventos_turno
		where turno_id = $1 and herramienta = 'send_message'`,
		reclamados[0].ID).Scan(&eventos); err != nil {
		t.Fatalf("no pude contar eventos: %v", err)
	}
	if eventos == 0 {
		t.Error("no quedo la traza de la herramienta")
	}

	// 6. el prompt llevaba el system prompt
	if len(llm.prompts) == 0 || llm.prompts[0] == "" {
		t.Error("no se armo el system prompt")
	}
}

// dos mensajes seguidos: el segundo espera, no se cuela.
func TestSegundoTurnoEsperaAlPrimero(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-serial-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		c := context.Background()
		// SiguientePendiente toma cualquier hilo: lo que dejen otros tests
		// en 'running' o 'queued' hace que este reclame el turno ajeno
		_, _ = pool.Exec(c, `update turnos set estado='done' where estado in ('running','queued')`)
		_, _ = pool.Exec(c, `delete from hilos where chat_jid = $1`, chat)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	st := &servicios.ServicioTurnos{Repo: repo, OwnerID: duenoDePrueba, WA: &waFalso{}}

	for _, m := range []string{"wamid.a", "wamid.b"} {
		if _, err := st.EncolarMensaje(ctx, chat, m, "texto "+m); err != nil {
			t.Fatalf("no pude encolar: %v", err)
		}
	}

	// reclamar el primero lo pone en running. se resuelve el hilo por el chat
	// de este test, no con SiguientePendiente: ese toma cualquier hilo de la
	// base y otro test podria ganarle la carrera
	hilo, errHilo := repo.HiloDeChat(ctx, duenoDePrueba, chat)
	if errHilo != nil {
		t.Fatal(errHilo)
	}
	primeros, _ := repo.Reclamar(ctx, hilo.ID)
	if len(primeros) != 1 {
		t.Fatalf("reclame %d", len(primeros))
	}

	// mientras corre, el que estaba en cola NO se reclama. el primer turno se
	// encolo junto al segundo, asi que hay uno pendiente
	segundos, err := repo.Reclamar(ctx, hilo.ID)
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(segundos) != 0 {
		t.Errorf("un hilo corrio dos turnos a la vez: %d", len(segundos))
	}
}

// el id de la herramienta que no existe no rompe nada: se le cuenta al modelo.
func TestHerramientaDesconocidaNoRompe(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-desc-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	llm := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{Llamadas: []servicios.LlamadaHerramienta{{ID: "c1", Nombre: "no_existe"}}},
		{Texto: "no pude"},
	}}

	agente := &servicios.Agente{
		LLM:           llm,
		Repo:          repo,
		Registrar:     herramientas.RegistrarParaTurno(t.TempDir()),
		LimiteVueltas: 4,
	}

	res, err := agente.Ejecutar(ctx, servicios.EntradaAgente{
		ChatJID: chat, Instruccion: "x",
	}, &waFalso{})
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if res.Respuesta != "no pude" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
}

// la memoria llega al prompt y el agente puede escribir en ella.
//
// es el recorrido de 6.4: el modelo llama memory_learn, se guarda, y en el
// turno siguiente el prompt ya lo lleva.
func TestMemoriaLlegaAlPromptYAprende(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-mem-e2e-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	slug := "test-aprende-" + time.Now().Format("150405")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
		_, _ = pool.Exec(context.Background(), `delete from memoria where slug = $1`, slug)
	})

	repo := repositorios.NuevoRepoAgente(pool)

	// vuelta 1: aprende. vuelta 2: termina
	llm := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{
			Llamadas: []servicios.LlamadaHerramienta{{
				ID: "c1", Nombre: "memory_learn",
				Argumentos: `{"area":"preferencias","slug":"` + slug + `","texto":"prefiere el te sin azucar","estado":"stated"}`,
			}},
			Motivo: "tool_calls",
		},
		{Texto: "apuntado", Motivo: "stop"},
	}}

	agente := &servicios.Agente{
		LLM:           llm,
		Repo:          repo,
		Memoria:       repo,
		Registrar:     herramientas.RegistrarParaTurno(t.TempDir()),
		LimiteVueltas: 5,
	}

	res, err := agente.Ejecutar(ctx, servicios.EntradaAgente{
		ChatJID: chat, Instruccion: "me gusta el te sin azucar", OwnerID: duenoDePrueba,
	}, &waFalso{})
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if res.Respuesta != "apuntado" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}

	// se guardo de verdad
	nota, err := repo.MemoriaNota(ctx, duenoDePrueba, "preferencias", slug)
	if err != nil {
		t.Fatalf("no se guardo la nota: %v", err)
	}
	if nota.Texto != "prefiere el te sin azucar" {
		t.Errorf("texto=%q", nota.Texto)
	}

	// y en un turno nuevo el prompt ya la lleva
	llm2 := &llmGuionizado{respuestas: []servicios.RespuestaLLM{{Texto: "ya lo se"}}}
	agente2 := &servicios.Agente{
		LLM: llm2, Repo: repo, Memoria: repo,
		Registrar:     herramientas.RegistrarParaTurno(t.TempDir()),
		LimiteVueltas: 3,
	}
	if _, err := agente2.Ejecutar(ctx, servicios.EntradaAgente{
		ChatJID: chat, Instruccion: "que te gusta", OwnerID: duenoDePrueba,
	}, &waFalso{}); err != nil {
		t.Fatalf("segundo turno fallo: %v", err)
	}

	if len(llm2.prompts) == 0 {
		t.Fatal("no se mando prompt")
	}
	if !strings.Contains(llm2.prompts[0], "te sin azucar") {
		t.Error("la memoria no llego al prompt del turno siguiente")
	}
}

// el agente puede consultarse a si mismo lo que sabe.
func TestOverviewDeMemoriaEnElTurno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	chat := "test-ov-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	llm := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{Llamadas: []servicios.LlamadaHerramienta{{ID: "c1", Nombre: "memory_read"}}},
		{Texto: "sé algo"},
	}}

	agente := &servicios.Agente{
		LLM: llm, Repo: repo, Memoria: repo,
		Registrar:     herramientas.RegistrarParaTurno(t.TempDir()),
		LimiteVueltas: 3,
	}
	if _, err := agente.Ejecutar(ctx, servicios.EntradaAgente{
		ChatJID: chat, Instruccion: "¿qué sabes de mí?", OwnerID: duenoDePrueba,
	}, &waFalso{}); err != nil {
		t.Fatalf("fallo: %v", err)
	}
}

// el agente contesta cuantos chats hay: el dato llega por el prompt y, si
// quiere los nombres, por la herramienta.
//
// es la prueba de la pregunta real «cuantos chats tengo en mi rous», que
// acabo en «no tengo acceso a la bandeja del CRM para contar tus
// conversaciones». cada pieza por separado pasaba; el recorrido no.
func TestElAgenteSabeCuantasConversacionesHay(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	dueno := "dueno-cuenta-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where owner_id = $1`, dueno)
	})

	repo := repositorios.NuevoRepoAgente(pool)
	primera, err := repo.CrearHiloWeb(ctx, dueno, "El 503 y la cuenta")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CrearHiloWeb(ctx, dueno, "Cena del equipo"); err != nil {
		t.Fatal(err)
	}

	// vuelta 1: el modelo quiere el indice. vuelta 2: contesta lo que leyo
	llm := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{
			Llamadas: []servicios.LlamadaHerramienta{{
				ID: "c1", Nombre: "conversation_list", Argumentos: `{}`,
			}},
			Motivo: "tool_calls",
		},
		{Texto: "tienes dos conversaciones", Motivo: "stop"},
	}}

	agente := &servicios.Agente{
		LLM:            llm,
		Repo:           repo,
		Conversaciones: repo,
		Registrar:      herramientas.RegistrarParaTurno(t.TempDir()),
		LimiteVueltas:  5,
	}

	// un turno de verdad en la base: la traza de herramientas necesita un
	// turno al que apuntar, y sin el la prueba ensuciaria los logs
	var turnoID int64
	if err := pool.QueryRow(ctx, `
		insert into turnos (hilo_id, origen, instruccion, estado, canal)
		values ($1, 'mensaje', 'cuantos chats tengo?', 'running', 'web')
		returning id`, primera.ID).Scan(&turnoID); err != nil {
		t.Fatalf("no pude crear el turno: %v", err)
	}

	res, err := agente.Ejecutar(ctx, servicios.EntradaAgente{
		TurnoID: turnoID, ChatJID: primera.UUID.String(),
		Instruccion: "cuantos chats tengo en mi rous?",
		OwnerID:     dueno, HiloID: primera.ID, Canal: "web",
	}, &waFalso{})
	if err != nil {
		t.Fatalf("el turno fallo: %v", err)
	}
	if res.Respuesta != "tienes dos conversaciones" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}

	// el prompt del turno ya lleva el numero: no hace falta ni la herramienta
	if len(llm.prompts) == 0 || !strings.Contains(llm.prompts[0], "tienes 2 conversaciones") {
		t.Fatalf("el prompt no dice cuantas conversaciones hay: %v", llm.prompts)
	}
	// y nombra la que esta abierta
	if !strings.Contains(llm.prompts[0], "El 503 y la cuenta") {
		t.Error("el prompt no dice en cual conversacion esta")
	}

	// la herramienta existio en la caja y devolvio el indice real: se mira el
	// mensaje de rol tool que recibio el modelo en la vuelta siguiente
	ofrecida := false
	for _, definicion := range llm.definiciones {
		if definicion.Nombre == "conversation_list" {
			ofrecida = true
		}
	}
	if !ofrecida {
		t.Error("el turno no ofrecio conversation_list")
	}

	salida := ""
	for _, vuelta := range llm.mensajes {
		for _, mensaje := range vuelta {
			if mensaje.Rol == "tool" && strings.Contains(mensaje.Contenido, "conversaciones en Rous") {
				salida = mensaje.Contenido
			}
		}
	}
	if !strings.Contains(salida, "tiene 2 conversaciones") ||
		!strings.Contains(salida, "Cena del equipo") {
		t.Errorf("el indice no trajo las conversaciones reales: %q", salida)
	}
}
