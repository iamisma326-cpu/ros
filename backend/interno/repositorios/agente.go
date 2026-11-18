// repositorio de turnos, hilos y memoria. la cola vive aqui.
package repositorios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

type RepoAgente struct {
	pool *pgxpool.Pool
}

func NuevoRepoAgente(pool *pgxpool.Pool) *RepoAgente {
	return &RepoAgente{pool: pool}
}

// ErrHiloNoExiste lo devuelve el reclamo cuando el hilo no esta.
var ErrHiloNoExiste = errors.New("el hilo no existe")

// HiloDeChat devuelve el hilo de un chat, creandolo si no existe.
//
// es "asegurar", no "obtener": la ingesta llama esto por cada mensaje y no
// quiere dos viajes a la base.
//
// el canal se deduce del chat: un jid real de whatsapp lleva @, y el chat de
// la interfaz no. asi el mismo punto de entrada sirve para los dos y nadie
// tiene que acordarse de pasar el canal.
func (r *RepoAgente) HiloDeChat(ctx context.Context, ownerID, chatJID string) (modelos.Hilo, error) {
	var h modelos.Hilo
	err := r.pool.QueryRow(ctx, `
		insert into hilos (owner_id, chat_jid, canal)
		values ($1, $2, $3)
		on conflict (owner_id, chat_jid) do update
		set actualizado = now()
		returning id, uuid, owner_id, chat_jid, canal, titulo, pausado, creado, actualizado`,
		ownerID, chatJID, CanalDeJID(chatJID)).
		Scan(&h.ID, &h.UUID, &h.OwnerID, &h.ChatJID, &h.Canal, &h.Titulo, &h.Pausado, &h.Creado, &h.Actualizado)
	return h, err
}

// CanalDeJID dice de donde viene un chat. los jid de whatsapp llevan @
// ("51999@s.whatsapp.net"); el chat de la interfaz usa "web:<dueno>".
func CanalDeJID(chatJID string) string {
	if strings.Contains(chatJID, "@") {
		return modelos.CanalWhatsApp
	}
	return modelos.CanalWeb
}

// ChatWeb es el chat_jid sintetico que tenia el unico hilo web de un dueno.
//
// desde la 0024 el hilo web no lleva chat_jid: su direccion es el uuid, y
// puede haber varios. esto se queda porque hay bases con hilos viejos que
// todavia lo llevan y alguna herramienta lo usa para nombrarlos.
func ChatWeb(ownerID string) string { return modelos.CanalWeb + ":" + ownerID }

// Encolar crea un turno en cola.
//
// devuelve false si ya existia uno para el mismo source_id: whatsapp reenvia
// mensajes y no queremos dos respuestas a lo mismo.
func (r *RepoAgente) Encolar(ctx context.Context, t modelos.Turno) (int64, bool, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into turnos (hilo_id, origen, source_id, instruccion, estado, canal)
		values ($1, $2, $3, $4, 'queued', $5)
		on conflict (hilo_id, source_id) where source_id <> '' do nothing
		returning id`,
		t.HiloID, t.Origen, t.SourceID, t.Instruccion, canalDe(t)).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil // ya estaba
		}
		return 0, false, err
	}
	return id, true, nil
}

// Reclamar toma los turnos en cola de un hilo y los marca corriendo.
//
// within las filas deja claro que un hilo corre un turno a la vez: el resto
// sigue en 'queued' hasta que este termine (§15.7).
func (r *RepoAgente) Reclamar(ctx context.Context, hiloID int64) ([]modelos.Turno, error) {
	// el filtro de "ya hay uno corriendo" es el que hace que un hilo corra un
	// turno a la vez. SKIP LOCKED evita que dos procesos tomen la misma fila;
	// esto evita que el mismo hilo tenga dos turnos vivos, que es otro problema.
	filas, err := r.pool.Query(ctx, `
		with ocupado as (
			select 1 from turnos
			where hilo_id = $1 and estado = 'running'
			limit 1
		), siguiente as (
			select id from turnos
			where hilo_id = $1 and estado = 'queued'
			  and not exists (select 1 from ocupado)
			order by creado
			limit 1
			for update skip locked
		)
		update turnos t
		set estado = 'running', empezado = now(), intentos = intentos + 1
		from siguiente s
		where t.id = s.id
		returning t.id, t.hilo_id, t.origen, t.source_id, t.instruccion,
		          t.estado, t.intentos, t.creado`,
		hiloID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []modelos.Turno{}
	for filas.Next() {
		var t modelos.Turno
		if err := filas.Scan(&t.ID, &t.HiloID, &t.Origen, &t.SourceID,
			&t.Instruccion, &t.Estado, &t.Intentos, &t.Creado); err != nil {
			return nil, err
		}
		salida = append(salida, t)
	}
	return salida, filas.Err()
}

// SiguientePendiente devuelve el hilo con un turno esperando, si hay.
//
// filtra por owner: sin ese filtro, el servidor en produccion reclama los
// turnos que otro proceso ha encolado (los de los tests de integracion, por
// ejemplo), los ejecuta de verdad contra el modelo y les pisa el coste. el
// fallo se ve como un test que mide 0.0004 cuando insertó 0.25.
func (r *RepoAgente) SiguientePendiente(ctx context.Context, ownerID string) (int64, bool, error) {
	var hiloID int64
	err := r.pool.QueryRow(ctx, `
		select t.hilo_id from turnos t
		join hilos h on h.id = t.hilo_id
		where t.estado = 'queued' and h.owner_id = $1
		order by t.creado
		limit 1`, ownerID).Scan(&hiloID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return hiloID, true, nil
}

// Terminar cierra un turno.
//
// el "where estado = 'running'" evita sobrescribir un turno que alguien
// cancelo mientras corria (§15.7, finishTurn).
func (r *RepoAgente) Terminar(ctx context.Context, t modelos.Turno) error {
	_, err := r.pool.Exec(ctx, `
		update turnos
		set estado = $2, respuesta = $3, error = $4,
		    tokens_entrada = $5, tokens_salida = $6, coste_usd = $7,
		    terminado = now()
		where id = $1 and estado = 'running'`,
		t.ID, t.Estado, t.Respuesta, t.Error,
		t.TokensEntrada, t.TokensSalida, t.CosteUSD)
	return err
}

// AnotarEvento deja una traza de lo que paso en el turno.
func (r *RepoAgente) AnotarEvento(ctx context.Context, e modelos.EventoTurno) error {
	_, err := r.pool.Exec(ctx, `
		insert into eventos_turno (turno_id, tipo, herramienta, contenido, datos)
		values ($1, $2, $3, $4, $5)`,
		e.TurnoID, e.Tipo, e.Herramienta, e.Contenido, e.Datos)
	return err
}

// Historial del hilo: los ultimos mensajes, para dar contexto al modelo.
func (r *RepoAgente) MensajesDeChat(ctx context.Context, chatJID string, limite int) ([]modelos.Mensaje, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	// del mas viejo al mas nuevo, que es el orden que espera el modelo
	filas, err := r.pool.Query(ctx, `
		select id, msg_id, chat_jid, sender_jid, from_me, ts, kind, texto, caption
		from messages
		where chat_jid = $1
		order by ts desc
		limit $2`, chatJID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []modelos.Mensaje
	for filas.Next() {
		var m modelos.Mensaje
		if err := filas.Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.AutorJID,
			&m.DesdeMi, &m.Momento, &m.Tipo, &m.Texto, &m.Caption); err != nil {
			return nil, err
		}
		salida = append(salida, m)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}

	// invertir: la consulta pidio los mas nuevos, el modelo quiere el orden
	for i, j := 0, len(salida)-1; i < j; i, j = i+1, j-1 {
		salida[i], salida[j] = salida[j], salida[i]
	}
	return salida, nil
}

// GastoDeHoy dice cuanto se llevo gastado hoy. lo usa el tope (§15.9).
//
// "hoy" es el dia del dueño, no el del servidor. la base corre en GMT, y con
// `current_date` el tope se reiniciaria a las 7 de la tarde en Lima, justo
// cuando mas se usa.
func (r *RepoAgente) GastoDeHoy(ctx context.Context, ownerID, zona string) (float64, error) {
	var total float64
	err := r.pool.QueryRow(ctx, `
		select coalesce(sum(t.coste_usd), 0)
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1
		  and t.creado >= date_trunc('day', now() at time zone $2) at time zone $2`,
		ownerID, zona).Scan(&total)
	return total, err
}

// GastoDelDia es el desglose que ve el dueño en /api/agente/gasto.
type GastoDelDia struct {
	Turnos         int64   `json:"turnos"`
	TurnosFallidos int64   `json:"turnos_fallidos"`
	TokensEntrada  int64   `json:"tokens_entrada"`
	TokensSalida   int64   `json:"tokens_salida"`
	CosteUSD       float64 `json:"coste_usd"`
}

// GastoDesglosado suma lo de hoy con sus tokens, para poder ver en que se va.
func (r *RepoAgente) GastoDesglosado(ctx context.Context, ownerID, zona string) (GastoDelDia, error) {
	var g GastoDelDia
	err := r.pool.QueryRow(ctx, `
		select count(*),
		       count(*) filter (where t.estado = 'failed'),
		       coalesce(sum(t.tokens_entrada), 0),
		       coalesce(sum(t.tokens_salida), 0),
		       coalesce(sum(t.coste_usd), 0)
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1
		  and t.creado >= date_trunc('day', now() at time zone $2) at time zone $2`,
		ownerID, zona).Scan(&g.Turnos, &g.TurnosFallidos,
		&g.TokensEntrada, &g.TokensSalida, &g.CosteUSD)
	return g, err
}

// Estadisticas del agente, para /api/estado.
type EstadisticasAgente struct {
	Turnos   int64   `json:"turnos"`
	EnCola   int64   `json:"en_cola"`
	Fallidos int64   `json:"fallidos"`
	GastoHoy float64 `json:"gasto_hoy_usd"`
	Memorias int64   `json:"memorias"`
}

func (r *RepoAgente) Estadisticas(ctx context.Context, ownerID string) (EstadisticasAgente, error) {
	var e EstadisticasAgente
	err := r.pool.QueryRow(ctx, `
		select
			count(*),
			count(*) filter (where t.estado = 'queued'),
			count(*) filter (where t.estado = 'failed'),
			coalesce(sum(t.coste_usd) filter (where t.creado >= current_date), 0)
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1`, ownerID).
		Scan(&e.Turnos, &e.EnCola, &e.Fallidos, &e.GastoHoy)
	if err != nil {
		return e, err
	}

	if err := r.pool.QueryRow(ctx, `
		select count(*) from memoria where owner_id = $1 and archivada_en is null`,
		ownerID).Scan(&e.Memorias); err != nil {
		return e, err
	}
	return e, nil
}

// ChatDeHilo devuelve el chat de un hilo. el turno puede ejecutarse mucho
// despues de que el mensaje llegara, asi que el jid se resuelve al ejecutar.
func (r *RepoAgente) ChatDeHilo(ctx context.Context, hiloID int64) (string, error) {
	var chatJID string
	// vacio en un hilo web: no hay chat de canal al que entregar nada, y esa
	// es justo la informacion que el envio necesita para elegir web
	err := r.pool.QueryRow(ctx, `select coalesce(chat_jid, '') from hilos where id = $1`, hiloID).Scan(&chatJID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrHiloNoExiste
		}
		return "", err
	}
	return chatJID, nil
}

// MemoriaParaPrompt devuelve las notas activas mas recientes, ya
// formateadas para el prompt.
//
// no es busqueda semantica (§15.5): con pocas notas, las ultimas son las que
// importan. cuando la memoria crezca, esto pasa a ILIKE o pgvector.
func (r *RepoAgente) MemoriaParaPrompt(ctx context.Context, ownerID string, limite int) ([]string, error) {
	if limite <= 0 || limite > 50 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select area, slug, texto, estado
		from memoria
		where owner_id = $1 and archivada_en is null
		order by actualizada desc
		limit $2`, ownerID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []string
	for filas.Next() {
		var area, slug, texto, estado string
		if err := filas.Scan(&area, &slug, &texto, &estado); err != nil {
			return nil, err
		}
		// el area y el estado se ven; el slug identifica la nota para poder
		// actualizarla sin duplicarla
		salida = append(salida, fmt.Sprintf("[%s/%s · %s] %s", area, slug, estado, texto))
	}
	return salida, filas.Err()
}

// TurnosRecientes lista los ultimos turnos para la interfaz.
func (r *RepoAgente) TurnosRecientes(ctx context.Context, ownerID string, limite int) ([]modelos.Turno, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select t.id, t.hilo_id, t.origen, t.source_id, t.instruccion, t.estado,
		       t.respuesta, t.error, t.tokens_entrada, t.tokens_salida,
		       t.coste_usd, t.intentos, t.creado, t.empezado, t.terminado,
		       t.pregunta, t.esperando_desde
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1
		order by t.creado desc
		limit $2`, ownerID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []modelos.Turno{}
	for filas.Next() {
		var t modelos.Turno
		var pregunta []byte
		if err := filas.Scan(&t.ID, &t.HiloID, &t.Origen, &t.SourceID, &t.Instruccion,
			&t.Estado, &t.Respuesta, &t.Error, &t.TokensEntrada, &t.TokensSalida,
			&t.CosteUSD, &t.Intentos, &t.Creado, &t.Empezado, &t.Terminado,
			&pregunta, &t.EsperandoDesde); err != nil {
			return nil, err
		}
		// la pregunta viaja a la interfaz: un turno esperando sin su pregunta
		// a la vista no dice a que se esta esperando
		if len(pregunta) > 0 {
			var p modelos.Pregunta
			if err := json.Unmarshal(pregunta, &p); err == nil {
				t.Pregunta = &p
			}
		}
		salida = append(salida, t)
	}
	return salida, filas.Err()
}

// canalDe decide por donde se entrega un turno. si no viene dicho, web: el
// chat de la interfaz es el caso normal y no depende de tener whatsapp.
func canalDe(t modelos.Turno) string {
	if t.Canal == "" {
		return modelos.CanalWeb
	}
	return t.Canal
}

// --- lo que necesita el chat de la interfaz ---

// MensajeDeHilo es un mensaje ya resuelto para pintar: quien lo dijo y que.
type MensajeDeHilo struct {
	ID int64
	// PublicID es el id que ve la interfaz. para lo que escribe el dueno es el
	// uuid que manda su cliente, asi que el globo optimista y el guardado se
	// reconocen como el mismo; con el id numerico salian los dos.
	PublicID string
	Papel    string // user | assistant
	Texto    string
	TurnoID  *string
	Creado   time.Time
	// Reaccion es la que puso el dueno desde la interfaz. nil = ninguna
	Reaccion *string
}

// AgregarMensajeAlHilo guarda un mensaje en el hilo y devuelve la fila creada.
//
// el papel distingue lo que dijo el dueno de lo que contesto el agente: la
// interfaz los pinta distinto y el modelo necesita saber cual es cual.
func (r *RepoAgente) AgregarMensajeAlHilo(ctx context.Context, hiloID int64, publicID, papel, texto string, turnoID *int64) (MensajeDeHilo, error) {
	// el uuid lo manda el cliente; si no lo es (curl, tests) la base genera uno
	if publicID != "" {
		if _, err := uuid.Parse(publicID); err != nil {
			publicID = ""
		}
	}
	var m MensajeDeHilo
	var creado time.Time
	// publicID vacio: la base genera uno. el uuid del cliente solo se acepta
	// si lo es, para no romper el tipo de la columna con ids de prueba
	err := r.pool.QueryRow(ctx, `
		insert into mensajes_hilo (hilo_id, public_id, papel, texto, turno_id)
		values ($1, coalesce(nullif($2, '')::uuid, gen_random_uuid()), $3, $4, $5)
		returning id, public_id, papel, texto, creado`,
		hiloID, publicID, papel, texto, turnoID).
		Scan(&m.ID, &m.PublicID, &m.Papel, &m.Texto, &creado)
	m.Creado = creado
	if turnoID != nil {
		s := fmt.Sprintf("%d", *turnoID)
		m.TurnoID = &s
	}
	return m, err
}

// MensajesDelHilo devuelve los ultimos mensajes del hilo, del mas viejo al
// mas nuevo (la interfaz los pinta en ese orden).
func (r *RepoAgente) MensajesDelHilo(ctx context.Context, hiloID int64, limite int) ([]MensajeDeHilo, error) {
	filas, err := r.pool.Query(ctx, `
		select id, public_id, papel, texto, turno_id, creado, reaccion
		from mensajes_hilo
		where hilo_id = $1
		order by creado desc, id desc
		limit $2`, hiloID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []MensajeDeHilo
	for filas.Next() {
		var m MensajeDeHilo
		var turno *int64
		if err := filas.Scan(&m.ID, &m.PublicID, &m.Papel, &m.Texto, &turno, &m.Creado, &m.Reaccion); err != nil {
			return nil, err
		}
		if turno != nil {
			s := fmt.Sprintf("%d", *turno)
			m.TurnoID = &s
		}
		lista = append(lista, m)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}

	// la consulta viene del mas nuevo al mas viejo para poder cortar por
	// limite; se invierte para que la interfaz los pinte en orden
	for i, j := 0, len(lista)-1; i < j; i, j = i+1, j-1 {
		lista[i], lista[j] = lista[j], lista[i]
	}
	return lista, nil
}

// TurnosDelHilo devuelve los ultimos turnos, del mas nuevo al mas viejo.
func (r *RepoAgente) TurnosDelHilo(ctx context.Context, hiloID int64, limite int) ([]modelos.Turno, error) {
	// la pregunta va aqui y no en una consulta aparte: la interfaz necesita
	// verla en la misma foto que el turno, o el turno sale "esperando" sin
	// decir de que
	filas, err := r.pool.Query(ctx, `
		select id, estado, origen, error, creado, terminado, pregunta
		from turnos
		where hilo_id = $1
		order by creado desc, id desc
		limit $2`, hiloID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.Turno
	for filas.Next() {
		var t modelos.Turno
		var pregunta []byte
		if err := filas.Scan(&t.ID, &t.Estado, &t.Origen, &t.Error, &t.Creado, &t.Terminado, &pregunta); err != nil {
			return nil, err
		}
		t.HiloID = hiloID
		if len(pregunta) > 0 {
			var p modelos.Pregunta
			if err := json.Unmarshal(pregunta, &p); err == nil {
				t.Pregunta = &p
			}
		}
		lista = append(lista, t)
	}
	return lista, filas.Err()
}

// CancelarPendientes marca como cancelados los turnos que aun no corrian.
func (r *RepoAgente) CancelarPendientes(ctx context.Context, hiloID int64) error {
	_, err := r.pool.Exec(ctx, `
		update turnos set estado = 'cancelled', terminado = now()
		where hilo_id = $1 and estado = 'queued'`, hiloID)
	return err
}

// LigarMensajeATurno deja dicho que turno responde a un mensaje del dueno.
func (r *RepoAgente) LigarMensajeATurno(ctx context.Context, mensajeID, turnoID int64) error {
	_, err := r.pool.Exec(ctx, `
		update mensajes_hilo set turno_id = $2 where id = $1`, mensajeID, turnoID)
	return err
}

// HiloPorID devuelve un hilo por su clave interna.
func (r *RepoAgente) HiloPorID(ctx context.Context, id int64) (modelos.Hilo, error) {
	// el chat_jid va con coalesce: un hilo web no tiene chat real y escanear
	// null en un string falla. mismo motivo que en hilos_web.go
	var h modelos.Hilo
	err := r.pool.QueryRow(ctx, `
		select id, uuid, owner_id, coalesce(chat_jid, ''), canal, titulo, pausado, creado, actualizado
		from hilos where id = $1`, id).
		Scan(&h.ID, &h.UUID, &h.OwnerID, &h.ChatJID, &h.Canal, &h.Titulo, &h.Pausado, &h.Creado, &h.Actualizado)
	return h, err
}

// ResultadoBusqueda es un mensaje que matchea una busqueda de texto.
type ResultadoBusqueda struct {
	MensajeDeHilo
	// Snippet es el texto con la coincidencia marcada (ts_headline). la
	// interfaz lo pinta debajo del remitente; vacio significa que el match
	// fue por ilike y el texto entero sirve igual
	Snippet   string `json:"snippet,omitempty"`
	HiloCanal string `json:"-"`
}

// BuscarMensajes busca en toda la conversacion del dueno: el hilo de la web y
// los hilos de whatsapp a la vez, porque "donde lo dijimos" no depende del
// canal. ordena por relevancia del match (ts_rank) y de ahí por fecha.
func (r *RepoAgente) BuscarMensajes(ctx context.Context, ownerID, consulta string, limite int) ([]ResultadoBusqueda, error) {
	consulta = strings.TrimSpace(consulta)
	if consulta == "" {
		return []ResultadoBusqueda{}, nil
	}
	if limite <= 0 || limite > 50 {
		limite = 20
	}
	if ownerID == "" {
		ownerID = "dueno"
	}

	filas, err := r.pool.Query(ctx, `
		select m.id, m.public_id, m.papel, m.texto, m.turno_id, m.creado,
		       coalesce(ts_headline('spanish', m.texto,
		           websearch_to_tsquery('spanish', $2),
		           'StartSel=<, StopSel=>, MaxWords=24, MinWords=6'), ''),
		       h.canal
		from mensajes_hilo m
		join hilos h on h.id = m.hilo_id
		where h.owner_id = $1
		  and (
		        m.busqueda @@ websearch_to_tsquery('spanish', $2)
		        or m.texto ilike '%' || $2 || '%'
		      )
		order by ts_rank(m.busqueda, websearch_to_tsquery('spanish', $2)) desc,
		        m.creado desc
		limit $3`, ownerID, consulta, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []ResultadoBusqueda{}
	for filas.Next() {
		var res ResultadoBusqueda
		var turno *int64
		if err := filas.Scan(&res.ID, &res.PublicID, &res.Papel, &res.Texto, &turno, &res.Creado,
			&res.Snippet, &res.HiloCanal); err != nil {
			return nil, err
		}
		if turno != nil {
			s := fmt.Sprintf("%d", *turno)
			res.TurnoID = &s
		}
		salida = append(salida, res)
	}
	return salida, filas.Err()
}

// IDDeMensaje traduce el id que usa la interfaz (el uuid publico) al id
// interno. acepta tambien el numerico, que es lo que mandan las rutas viejas y
// los tests.
func (r *RepoAgente) IDDeMensaje(ctx context.Context, ownerID, mensajeID string) (int64, bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var id int64
	// $2 va como texto a proposito: si se castea en el propio argumento,
	// postgres fija el tipo en el parseo y revienta con "invalid input syntax
	// for type bigint" antes de evaluar el case. el case, ademas, evita
	// castear a uuid lo que no lo es.
	err := r.pool.QueryRow(ctx, `
		select m.id
		from mensajes_hilo m
		join hilos h on h.id = m.hilo_id
		where h.owner_id = $1
		  and (
		    m.id = case when $2::text ~ '^[0-9]{1,18}$' then $2::text::bigint end
		    or m.public_id = case
		         when $2::text ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
		         then $2::text::uuid end
		  )
		limit 1`, ownerID, mensajeID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// ReaccionarAMensaje pone o quita la reaccion del dueno a un mensaje del hilo.
// reaccion vacia la quita. devuelve false si el mensaje no existe o es de otro
// dueno: el controlador responde 404 sin distinguir los dos casos.
func (r *RepoAgente) ReaccionarAMensaje(ctx context.Context, ownerID, mensajeID, reaccion string) (bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	id, existe, err := r.IDDeMensaje(ctx, ownerID, mensajeID)
	if err != nil {
		return false, err
	}
	if !existe {
		return false, nil
	}
	var marcador int
	err = r.pool.QueryRow(ctx, `
		update mensajes_hilo m
		set reaccion = nullif($3, '')
		from hilos h
		where m.id = $1
		  and h.id = m.hilo_id
		  and h.owner_id = $2
		returning 1`, id, ownerID, reaccion).Scan(&marcador)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ReiniciarConversacion abre una conversacion nueva y deja la anterior donde
// esta.
//
// antes se renombraba el chat_jid del hilo viejo para que dejara de ser "el
// chat web" y la interfaz empezara en blanco. con varios hilos por dueno eso
// ya no hace falta: el hilo viejo es una conversacion con su nombre, y el
// boton de conversacion nueva es solo otro hilo mas.
func (r *RepoAgente) ReiniciarConversacion(ctx context.Context, ownerID string) (modelos.Hilo, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return r.CrearHiloWeb(ctx, ownerID, "")
}

// MensajesAlrededor devuelve los mensajes cercanos a uno dado, del mas viejo al
// mas nuevo. Es lo que usa la interfaz al saltar a un resultado de busqueda:
// sin contexto alrededor, el mensaje aparece solo y no se entiende.
func (r *RepoAgente) MensajesAlrededor(ctx context.Context, ownerID, mensajeID string, cuantos int) ([]MensajeDeHilo, error) {
	id, existe, err := r.IDDeMensaje(ctx, ownerID, mensajeID)
	if err != nil {
		return nil, err
	}
	if !existe {
		return []MensajeDeHilo{}, nil
	}
	if cuantos <= 0 || cuantos > 100 {
		cuantos = 20
	}
	// hay que acotar por el hilo del mensaje, no por el chat web: el salto
	// puede caer en una conversacion vieja ya reiniciada
	var hiloID int64
	err = r.pool.QueryRow(ctx, `
		select h.id from hilos h join mensajes_hilo m on m.hilo_id = h.id
		where m.id = $1 and h.owner_id = $2`, id, ownerID).Scan(&hiloID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []MensajeDeHilo{}, nil
		}
		return nil, err
	}

	filas, err := r.pool.Query(ctx, `
		select id, public_id, papel, texto, turno_id, creado, reaccion
		from mensajes_hilo
		where hilo_id = $1
		  and id between $2::bigint - $3::bigint and $2::bigint + $3::bigint
		order by creado, id`, hiloID, id, cuantos/2)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []MensajeDeHilo{}
	for filas.Next() {
		var m MensajeDeHilo
		var turno *int64
		if err := filas.Scan(&m.ID, &m.PublicID, &m.Papel, &m.Texto, &turno, &m.Creado, &m.Reaccion); err != nil {
			return nil, err
		}
		if turno != nil {
			s := fmt.Sprintf("%d", *turno)
			m.TurnoID = &s
		}
		salida = append(salida, m)
	}
	return salida, filas.Err()
}
