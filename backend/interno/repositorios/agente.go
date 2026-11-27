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

var ErrHiloNoExiste = errors.New("el hilo no existe")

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

func CanalDeJID(chatJID string) string {
	if strings.HasPrefix(chatJID, "telegram:") {
		return modelos.CanalTelegram
	}
	if strings.Contains(chatJID, "@") {
		return modelos.CanalWhatsApp
	}
	return modelos.CanalWeb
}

func ChatWeb(ownerID string) string { return modelos.CanalWeb + ":" + ownerID }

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
			return 0, false, nil
		}
		return 0, false, err
	}
	return id, true, nil
}

func (r *RepoAgente) Reclamar(ctx context.Context, hiloID int64) ([]modelos.Turno, error) {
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

func (r *RepoAgente) AnotarEvento(ctx context.Context, e modelos.EventoTurno) error {
	_, err := r.pool.Exec(ctx, `
		insert into eventos_turno (turno_id, tipo, herramienta, contenido, datos)
		values ($1, $2, $3, $4, $5)`,
		e.TurnoID, e.Tipo, e.Herramienta, e.Contenido, e.Datos)
	return err
}

func (r *RepoAgente) MensajesDeChat(ctx context.Context, chatJID string, limite int) ([]modelos.Mensaje, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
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

	for i, j := 0, len(salida)-1; i < j; i, j = i+1, j-1 {
		salida[i], salida[j] = salida[j], salida[i]
	}
	return salida, nil
}

func (r *RepoAgente) GastoDeHoy(ctx context.Context, ownerID, zona string) (float64, error) {
	var total float64
	err := r.pool.QueryRow(ctx, `
		select coalesce(sum(t.coste_usd), 0)
		from turnos t
		join hilos h on h.id = t.hilo_id
		where h.owner_id = $1
		  and t.origen <> 'prueba'
		  and t.creado >= date_trunc('day', now() at time zone $2) at time zone $2`,
		ownerID, zona).Scan(&total)
	return total, err
}

type GastoDelDia struct {
	Turnos         int64   `json:"turnos"`
	TurnosFallidos int64   `json:"turnos_fallidos"`
	TokensEntrada  int64   `json:"tokens_entrada"`
	TokensSalida   int64   `json:"tokens_salida"`
	CosteUSD       float64 `json:"coste_usd"`
}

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
		  and t.origen <> 'prueba'
		  and t.creado >= date_trunc('day', now() at time zone $2) at time zone $2`,
		ownerID, zona).Scan(&g.Turnos, &g.TurnosFallidos,
		&g.TokensEntrada, &g.TokensSalida, &g.CosteUSD)
	return g, err
}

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
		where h.owner_id = $1 and t.origen <> 'prueba'`, ownerID).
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

func (r *RepoAgente) ChatDeHilo(ctx context.Context, hiloID int64) (string, error) {
	var chatJID string
	err := r.pool.QueryRow(ctx, `select coalesce(chat_jid, '') from hilos where id = $1`, hiloID).Scan(&chatJID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrHiloNoExiste
		}
		return "", err
	}
	return chatJID, nil
}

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
		salida = append(salida, fmt.Sprintf("[%s/%s · %s] %s", area, slug, estado, texto))
	}
	return salida, filas.Err()
}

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
		where h.owner_id = $1 and t.origen <> 'prueba'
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

func canalDe(t modelos.Turno) string {
	if t.Canal == "" {
		return modelos.CanalWeb
	}
	return t.Canal
}

type MensajeDeHilo struct {
	ID       int64
	PublicID string
	Papel    string
	Texto    string
	TurnoID  *string
	Creado   time.Time
	Reaccion *string
	// Adjuntos son los ficheros que el dueño mandó con este mensaje. el
	// agente los necesita para poder ver las imágenes: sin esto solo sabía
	// que existían y contestaba que no podía abrirlas
	Adjuntos []uuid.UUID
}

func (r *RepoAgente) AgregarMensajeAlHilo(ctx context.Context, hiloID int64, publicID, papel, texto string, turnoID *int64) (MensajeDeHilo, error) {
	if publicID != "" {
		if _, err := uuid.Parse(publicID); err != nil {
			publicID = ""
		}
	}
	var m MensajeDeHilo
	var creado time.Time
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

func (r *RepoAgente) MensajesDelHilo(ctx context.Context, hiloID int64, limite int) ([]MensajeDeHilo, error) {
	filas, err := r.pool.Query(ctx, `
		select id, public_id, papel, texto, turno_id, creado, reaccion,
		       coalesce(adjuntos, '{}')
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
		if err := filas.Scan(&m.ID, &m.PublicID, &m.Papel, &m.Texto, &turno, &m.Creado,
			&m.Reaccion, &m.Adjuntos); err != nil {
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

	for i, j := 0, len(lista)-1; i < j; i, j = i+1, j-1 {
		lista[i], lista[j] = lista[j], lista[i]
	}
	return lista, nil
}

func (r *RepoAgente) TurnosDelHilo(ctx context.Context, hiloID int64, limite int) ([]modelos.Turno, error) {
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

func (r *RepoAgente) CancelarPendientes(ctx context.Context, hiloID int64) error {
	_, err := r.pool.Exec(ctx, `
		update turnos set estado = 'cancelled', terminado = now()
		where hilo_id = $1 and estado = 'queued'`, hiloID)
	return err
}

func (r *RepoAgente) LigarMensajeATurno(ctx context.Context, mensajeID, turnoID int64) error {
	_, err := r.pool.Exec(ctx, `
		update mensajes_hilo set turno_id = $2 where id = $1`, mensajeID, turnoID)
	return err
}

func (r *RepoAgente) HiloPorID(ctx context.Context, id int64) (modelos.Hilo, error) {
	var h modelos.Hilo
	err := r.pool.QueryRow(ctx, `
		select id, uuid, owner_id, coalesce(chat_jid, ''), canal, titulo, pausado, creado, actualizado
		from hilos where id = $1`, id).
		Scan(&h.ID, &h.UUID, &h.OwnerID, &h.ChatJID, &h.Canal, &h.Titulo, &h.Pausado, &h.Creado, &h.Actualizado)
	return h, err
}

type ResultadoBusqueda struct {
	MensajeDeHilo
	Snippet   string `json:"snippet,omitempty"`
	HiloCanal string `json:"-"`
}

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

func (r *RepoAgente) IDDeMensaje(ctx context.Context, ownerID, mensajeID string) (int64, bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var id int64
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

func (r *RepoAgente) ReiniciarConversacion(ctx context.Context, ownerID string) (modelos.Hilo, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return r.CrearHiloWeb(ctx, ownerID, "")
}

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
		if err := filas.Scan(&m.ID, &m.PublicID, &m.Papel, &m.Texto, &turno, &m.Creado,
			&m.Reaccion, &m.Adjuntos); err != nil {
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
