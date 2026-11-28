package repositorios

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

// Los agentes y sus versiones.
//
// La versión publicada es un puntero: publicar mueve `agentes.publicado_id` y
// archiva la anterior. Ninguna versión se reescribe, así que un turno que
// empezó con la versión 3 se puede auditar contra la versión 3.

// ErrAgenteNoExiste = el agente pedido no está o no es de este dueño.
var ErrAgenteNoExiste = errors.New("el agente no existe")

// ErrVersionNoExiste = la versión pedida no existe o no es de ese agente.
var ErrVersionNoExiste = errors.New("la versión del agente no existe")

// RepoAgentes agrupa las consultas de agentes y versiones.
type RepoAgentes struct{ pool *pgxpool.Pool }

func NuevoRepoAgentes(pool *pgxpool.Pool) *RepoAgentes { return &RepoAgentes{pool: pool} }

const columnasAgente = `
  a.id, a.uuid, a.owner_id, a.nombre, a.descripcion, a.color, a.estado,
  a.es_defecto, a.prioridad, a.publicado_id, a.creado, a.actualizado`

const columnasVersion = `
  v.id, v.agente_id, v.numero, v.estado, v.prompt, v.proveedor, v.modelo,
  v.temperatura, v.max_pasos, v.tope_tokens, v.tope_costo, v.herramientas,
  v.habilidades, v.disparadores, v.handoff, v.creado, v.publicado`

func leerAgente(row pgx.Row) (modelos.Agente, error) {
	var a modelos.Agente
	var uuidRaw uuid.UUID
	err := row.Scan(&a.ID, &uuidRaw, &a.OwnerID, &a.Nombre, &a.Descripcion, &a.Color,
		&a.Estado, &a.EsDefecto, &a.Prioridad, &a.PublicadoID, &a.Creado, &a.Actualizado)
	if err != nil {
		return modelos.Agente{}, err
	}
	a.UUID = uuidRaw
	return a, nil
}

func leerVersion(row pgx.Row) (modelos.VersionAgente, error) {
	var v modelos.VersionAgente
	var temperatura, topeCosto float64
	var disparadores, handoff []byte
	err := row.Scan(&v.ID, &v.AgenteID, &v.Numero, &v.Estado, &v.Prompt, &v.Proveedor,
		&v.Modelo, &temperatura, &v.MaxPasos, &v.TopeTokens, &topeCosto, &v.Herramientas,
		&v.Habilidades, &disparadores, &handoff, &v.Creado, &v.Publicado)
	if err != nil {
		return modelos.VersionAgente{}, err
	}
	v.Temperatura = temperatura
	v.TopeCosto = topeCosto
	if len(disparadores) > 0 {
		_ = json.Unmarshal(disparadores, &v.Disparadores)
	}
	if len(handoff) > 0 {
		_ = json.Unmarshal(handoff, &v.Handoff)
	}
	if v.Disparadores == nil {
		v.Disparadores = map[string]any{}
	}
	if v.Handoff == nil {
		v.Handoff = map[string]any{}
	}
	return v, nil
}

// Listar devuelve los agentes de la cuenta con su estado y su consumo. La
// lista tiene que poder decir «cuánto gastó este agente» sin que la interfaz
// haga cuentas. Las pruebas del panel no cuentan: no son gasto de nadie.
func (r *RepoAgentes) Listar(ctx context.Context, ownerID string) ([]modelos.Agente, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasAgente+`,
		  (select count(*) from agente_versiones v where v.agente_id = a.id),
		  (select count(*) from conversations c where c.agente_id = a.id),
		  (select count(*) from turnos t where t.agente_id = a.id and t.origen <> 'prueba'),
		  (select coalesce(sum(t.coste_usd), 0) from turnos t
		     where t.agente_id = a.id and t.origen <> 'prueba'),
		  (select coalesce(sum(t.coste_usd), 0) from turnos t
		     where t.agente_id = a.id and t.origen <> 'prueba'
		       and t.creado > now() - interval '30 days'),
		  (select max(t.creado) from turnos t
		     where t.agente_id = a.id and t.origen <> 'prueba')
		from agentes a
		where a.owner_id = $1
		order by a.es_defecto desc, a.nombre asc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.Agente
	for filas.Next() {
		var a modelos.Agente
		var uuidRaw uuid.UUID
		if err := filas.Scan(&a.ID, &uuidRaw, &a.OwnerID, &a.Nombre, &a.Descripcion, &a.Color,
			&a.Estado, &a.EsDefecto, &a.Prioridad, &a.PublicadoID, &a.Creado, &a.Actualizado,
			&a.Versiones, &a.Asignadas, &a.Turnos, &a.CosteUSD, &a.CosteMesUSD, &a.UltimoUso); err != nil {
			return nil, err
		}
		a.UUID = uuidRaw
		lista = append(lista, a)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	for i := range lista {
		version, err := r.VersionPublicada(ctx, lista[i].ID)
		if err == nil {
			lista[i].VersionPublicada = &version
		}
	}
	return lista, nil
}

// PorID busca un agente por su id interno.
func (r *RepoAgentes) PorID(ctx context.Context, ownerID string, id int64) (modelos.Agente, error) {
	a, err := leerAgente(r.pool.QueryRow(ctx, `
		select `+columnasAgente+`
		from agentes a
		where a.id = $1 and a.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Agente{}, ErrAgenteNoExiste
	}
	if err != nil {
		return modelos.Agente{}, err
	}
	// La versión que está en uso se carga también aquí: el editor tiene que
	// saber qué es lo que usan los chats para poder deshacer un cambio.
	if version, err := r.VersionPublicada(ctx, id); err == nil {
		a.VersionPublicada = &version
	}
	return a, nil
}

// PorUUID busca un agente por su uuid.
func (r *RepoAgentes) PorUUID(ctx context.Context, ownerID string, id uuid.UUID) (modelos.Agente, error) {
	a, err := leerAgente(r.pool.QueryRow(ctx, `
		select `+columnasAgente+`
		from agentes a
		where a.uuid = $1 and a.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Agente{}, ErrAgenteNoExiste
	}
	return a, err
}

// Crear da de alta un agente.
func (r *RepoAgentes) Crear(ctx context.Context, a modelos.Agente) (modelos.Agente, error) {
	var uuidRaw uuid.UUID
	err := r.pool.QueryRow(ctx, `
		insert into agentes (owner_id, nombre, descripcion, color, estado, es_defecto)
		values ($1, $2, $3, $4, $5, $6)
		returning uuid`,
		a.OwnerID, a.Nombre, a.Descripcion, a.Color, a.Estado, a.EsDefecto).Scan(&uuidRaw)
	if err != nil {
		return modelos.Agente{}, err
	}
	return r.PorUUID(ctx, a.OwnerID, uuidRaw)
}

// CambioAgente son los datos que se pueden editar de un agente.
type CambioAgente struct {
	Nombre      *string
	Descripcion *string
	Color       *string
	Estado      *string
	EsDefecto   *bool
	Prioridad   *int
}

// Actualizar cambia los datos del agente. La versión publicada no se toca
// aquí: eso tiene su propio camino.
func (r *RepoAgentes) Actualizar(ctx context.Context, ownerID string, id int64, cambio CambioAgente) (modelos.Agente, error) {
	a, err := r.PorID(ctx, ownerID, id)
	if err != nil {
		return modelos.Agente{}, err
	}
	if cambio.Nombre != nil {
		a.Nombre = *cambio.Nombre
	}
	if cambio.Descripcion != nil {
		a.Descripcion = *cambio.Descripcion
	}
	if cambio.Color != nil {
		a.Color = *cambio.Color
	}
	if cambio.Estado != nil {
		a.Estado = *cambio.Estado
	}
	if cambio.EsDefecto != nil {
		a.EsDefecto = *cambio.EsDefecto
	}
	if cambio.Prioridad != nil {
		a.Prioridad = *cambio.Prioridad
	}
	if a.EsDefecto {
		// solo puede haber un agente por defecto: se aparta el que lo era.
		if _, err := r.pool.Exec(ctx, `
			update agentes set es_defecto = false, actualizado = now()
			where owner_id = $1 and es_defecto and id <> $2`, ownerID, id); err != nil {
			return modelos.Agente{}, err
		}
	}
	_, err = r.pool.Exec(ctx, `
		update agentes set
		  nombre = $2, descripcion = $3, color = $4, estado = $5,
		  es_defecto = $6, prioridad = $8, actualizado = now()
		where id = $1 and owner_id = $7`,
		id, a.Nombre, a.Descripcion, a.Color, a.Estado, a.EsDefecto, ownerID, a.Prioridad)
	if err != nil {
		return modelos.Agente{}, err
	}
	return r.PorID(ctx, ownerID, id)
}

// Archivar deja al agente en el limbo: sigue existiendo y sus turnos se ven,
// pero no atiende conversaciones nuevas.
func (r *RepoAgentes) Archivar(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `
		update agentes set estado = 'archivado', es_defecto = false, actualizado = now()
		where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrAgenteNoExiste
	}
	return nil
}

// Eliminar borra al agente de verdad: sus versiones, sus reglas y la
// memoria que escribió se van con él (las tablas lo hacen solas con
// «on delete cascade»). El historial de los chats y de los turnos que atendió
// se queda, sin agente, para que no se pierdan las conversaciones.
func (r *RepoAgentes) Eliminar(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `
		delete from agentes where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrAgenteNoExiste
	}
	return nil
}

// CrearVersion guarda una versión nueva. El número es correlativo dentro del
// agente: no se puede repetir.
func (r *RepoAgentes) CrearVersion(ctx context.Context, v modelos.VersionAgente) (modelos.VersionAgente, error) {
	// Las listas vacías significan «todas las herramientas»: en la base se
	// guardan como lista vacía, no como null.
	if v.Herramientas == nil {
		v.Herramientas = []string{}
	}
	if v.Habilidades == nil {
		v.Habilidades = []string{}
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into agente_versiones (
		  agente_id, numero, estado, prompt, proveedor, modelo, temperatura,
		  max_pasos, tope_tokens, tope_costo, herramientas, habilidades,
		  disparadores, handoff)
		values ($1,
		  (select coalesce(max(numero), 0) + 1 from agente_versiones where agente_id = $1),
		  $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		returning id`,
		v.AgenteID, v.Estado, v.Prompt, v.Proveedor, v.Modelo, v.Temperatura,
		v.MaxPasos, v.TopeTokens, v.TopeCosto, v.Herramientas, v.Habilidades,
		jsonbTexto(v.Disparadores), jsonbTexto(v.Handoff)).Scan(&id)
	if err != nil {
		return modelos.VersionAgente{}, err
	}
	return r.VersionPorID(ctx, v.AgenteID, id)
}

// VersionPorID busca una versión concreta de un agente.
func (r *RepoAgentes) VersionPorID(ctx context.Context, agenteID, id int64) (modelos.VersionAgente, error) {
	v, err := leerVersion(r.pool.QueryRow(ctx, `
		select `+columnasVersion+`
		from agente_versiones v
		where v.id = $1 and v.agente_id = $2`, id, agenteID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.VersionAgente{}, ErrVersionNoExiste
	}
	return v, err
}

// VersionPublicada devuelve la versión viva del agente. Si no hay ninguna
// publicada, devuelve un error: el agente todavía no está listo para atender.
func (r *RepoAgentes) VersionPublicada(ctx context.Context, agenteID int64) (modelos.VersionAgente, error) {
	v, err := leerVersion(r.pool.QueryRow(ctx, `
		select `+columnasVersion+`
		from agente_versiones v
		join agentes a on a.publicado_id = v.id
		where a.id = $1`, agenteID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.VersionAgente{}, ErrVersionNoExiste
	}
	return v, err
}

// VersionPublicadaAnterior devuelve la versión que estaba en uso antes de la
// actual: sirve para deshacer el último cambio.
func (r *RepoAgentes) VersionPublicadaAnterior(ctx context.Context, agenteID int64) (modelos.VersionAgente, error) {
	actual, err := r.VersionPublicada(ctx, agenteID)
	if err != nil {
		return modelos.VersionAgente{}, err
	}
	v, err := leerVersion(r.pool.QueryRow(ctx, `
		select `+columnasVersion+`
		from agente_versiones v
		where v.agente_id = $1 and v.estado = 'archivada' and v.numero < $2
		order by v.numero desc
		limit 1`, agenteID, actual.Numero))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.VersionAgente{}, ErrVersionNoExiste
	}
	return v, err
}

// BorrarBorradores quita los borradores sueltos de un agente. Cuando el dueño
// guarda, lo guardado pasa a estar en uso enseguida: los borradores que
// quedaran serían medias verdades que nadie puede volver a usar.
func (r *RepoAgentes) BorrarBorradores(ctx context.Context, agenteID, conservarID int64) error {
	_, err := r.pool.Exec(ctx, `
		delete from agente_versiones
		where agente_id = $1 and estado = 'borrador' and id <> $2`, agenteID, conservarID)
	return err
}

// Versiones devuelve el historial del agente, de la más nueva a la más vieja.
func (r *RepoAgentes) Versiones(ctx context.Context, agenteID int64) ([]modelos.VersionAgente, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasVersion+`
		from agente_versiones v
		where v.agente_id = $1
		order by v.numero desc`, agenteID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.VersionAgente
	for filas.Next() {
		v, err := leerVersion(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, v)
	}
	return lista, filas.Err()
}

// BorrarVersionBorrador tira un borrador que nunca se publicó. Las versiones
// publicadas no se borran: son el historial.
func (r *RepoAgentes) BorrarVersionBorrador(ctx context.Context, agenteID, id int64) error {
	res, err := r.pool.Exec(ctx, `
		delete from agente_versiones
		where id = $1 and agente_id = $2 and estado = 'borrador'`, id, agenteID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrVersionNoExiste
	}
	return nil
}

// Publicar hace viva una versión: mueve el puntero del agente y archiva la
// que estaba publicada. La versión anterior se conserva entera.
func (r *RepoAgentes) Publicar(ctx context.Context, ownerID string, agenteID, versionID int64) (modelos.VersionAgente, error) {
	a, err := r.PorID(ctx, ownerID, agenteID)
	if err != nil {
		return modelos.VersionAgente{}, err
	}
	if _, err := r.VersionPorID(ctx, agenteID, versionID); err != nil {
		return modelos.VersionAgente{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return modelos.VersionAgente{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		update agente_versiones set estado = 'archivada'
		where agente_id = $1 and estado = 'publicada'`, agenteID); err != nil {
		return modelos.VersionAgente{}, err
	}
	if _, err := tx.Exec(ctx, `
		update agente_versiones set estado = 'publicada', publicado = now()
		where id = $1 and agente_id = $2`, versionID, agenteID); err != nil {
		return modelos.VersionAgente{}, err
	}
	if _, err := tx.Exec(ctx, `
		update agentes set publicado_id = $2, actualizado = now()
		where id = $1 and owner_id = $3`, agenteID, versionID, ownerID); err != nil {
		return modelos.VersionAgente{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return modelos.VersionAgente{}, err
	}
	_ = a
	return r.VersionPorID(ctx, agenteID, versionID)
}

// PorDefecto devuelve el agente por defecto de la cuenta.
func (r *RepoAgentes) PorDefecto(ctx context.Context, ownerID string) (modelos.Agente, error) {
	a, err := leerAgente(r.pool.QueryRow(ctx, `
		select `+columnasAgente+`
		from agentes a
		where a.owner_id = $1 and a.es_defecto and a.estado <> 'archivado'
		limit 1`, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Agente{}, ErrAgenteNoExiste
	}
	return a, err
}

// Asignar deja que una conversación la atienda un agente. Con agenteID en
// cero se quita la asignación y vuelve el agente por defecto.
func (r *RepoAgentes) Asignar(ctx context.Context, ownerID, chatJID string, agenteID int64) error {
	if agenteID == 0 {
		_, err := r.pool.Exec(ctx, `
			update conversations set agente_id = null where chat_jid = $1`, chatJID)
		return err
	}
	if _, err := r.PorID(ctx, ownerID, agenteID); err != nil {
		return err
	}
	res, err := r.pool.Exec(ctx, `
		update conversations set agente_id = $2 where chat_jid = $1`, chatJID, agenteID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		// la conversación puede no existir todavia: se crea sin historial.
		_, err = r.pool.Exec(ctx, `
			insert into conversations (chat_jid, agente_id) values ($1, $2)
			on conflict (chat_jid) do update set agente_id = excluded.agente_id`,
			chatJID, agenteID)
		return err
	}
	return nil
}

// AgenteDeConversacion dice qué agente atiende una conversación: el que se
// le asignó o, si no tiene ninguno, el que está publicado.
func (r *RepoAgentes) AgenteDeConversacion(ctx context.Context, ownerID, chatJID string) (modelos.Agente, error) {
	a, err := leerAgente(r.pool.QueryRow(ctx, `
		select `+columnasAgente+`
		from agentes a
		where a.id = (select agente_id from conversations where chat_jid = $1)`, chatJID))
	if err == nil {
		return a, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return modelos.Agente{}, err
	}
	return r.PorDefecto(ctx, ownerID)
}

// ConversacionesDeAgente lista los chats que atiende un agente.
func (r *RepoAgentes) ConversacionesDeAgente(ctx context.Context, agenteID int64, limite int) ([]string, error) {
	if limite <= 0 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select chat_jid from conversations
		where agente_id = $1
		order by ultimo_mensaje_at desc nulls last
		limit $2`, agenteID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []string
	for filas.Next() {
		var jid string
		if err := filas.Scan(&jid); err != nil {
			return nil, err
		}
		lista = append(lista, jid)
	}
	return lista, filas.Err()
}

// Consumo cuenta lo que un agente gastó en una ventana. Sin ventana se toma
// el mes en curso. Las pruebas del panel no cuentan: no las pidió ningún
// cliente, y si contaran, probar un prompt subiría la factura de la cuenta.
func (r *RepoAgentes) Consumo(ctx context.Context, agenteID int64, desde, hasta time.Time) (modelos.ConsumoAgente, error) {
	var consumo modelos.ConsumoAgente
	consumo.Desde = desde
	consumo.Hasta = hasta
	err := r.pool.QueryRow(ctx, `
		select count(*), coalesce(sum(tokens_entrada + tokens_salida), 0),
		       coalesce(sum(coste_usd), 0),
		       count(*) filter (where estado = 'failed'),
		       coalesce(avg(latencia_ms), 0)
		from turnos
		where agente_id = $1 and creado between $2 and $3 and origen <> 'prueba'`,
		agenteID, desde, hasta).Scan(&consumo.Turnos, &consumo.Tokens, &consumo.CosteUSD,
		&consumo.TurnosFallidos, &consumo.LatenciaMs)
	return consumo, err
}

// TurnoAgente es una ejecución del agente con su conversación y su traza.
type TurnoAgente struct {
	ID            int64
	Conversacion  string
	AgenteID      int64
	VersionNumero int
	Estado        string
	Instruccion   string
	Respuesta     string
	Error         string
	TokensEntrada int64
	TokensSalida  int64
	CosteUSD      float64
	LatenciaMs    int
	Canal         string
	Creado        time.Time
	Terminado     *time.Time
	Herramientas  []string
	// Origen distingue una prueba del panel de una conversación real.
	Origen string
}

// Runs lista las últimas ejecuciones de un agente.
func (r *RepoAgentes) Runs(ctx context.Context, agenteID int64, limite int) ([]TurnoAgente, error) {
	if limite <= 0 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select t.id, coalesce(c.chat_jid, ''), coalesce(t.agente_id, 0),
		       t.version_numero, t.estado, t.instruccion, t.respuesta, t.error,
		       t.tokens_entrada, t.tokens_salida, t.coste_usd, t.latencia_ms,
		       t.canal, t.creado, t.terminado, t.herramientas, t.origen
		from turnos t
		left join hilos h on h.id = t.hilo_id
		left join conversations c on c.chat_jid = h.chat_jid
		where t.agente_id = $1
		order by t.creado desc
		limit $2`, agenteID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []TurnoAgente
	for filas.Next() {
		var t TurnoAgente
		if err := filas.Scan(&t.ID, &t.Conversacion, &t.AgenteID, &t.VersionNumero, &t.Estado,
			&t.Instruccion, &t.Respuesta, &t.Error, &t.TokensEntrada, &t.TokensSalida,
			&t.CosteUSD, &t.LatenciaMs, &t.Canal, &t.Creado, &t.Terminado, &t.Herramientas, &t.Origen); err != nil {
			return nil, err
		}
		lista = append(lista, t)
	}
	return lista, filas.Err()
}

// AsignarTurno deja anotado en el turno qué agente y qué versión lo
// atendieron.
func (r *RepoAgentes) AsignarTurno(ctx context.Context, turnoID, agenteID, versionID int64, versionNumero int) error {
	_, err := r.pool.Exec(ctx, `
		update turnos set agente_id = $2, version_id = $3, version_numero = $4
		where id = $1`, turnoID, agenteID, versionID, versionNumero)
	return err
}

// GuardarHerramientasDeTurno anota qué herramientas se usaron.
func (r *RepoAgentes) GuardarHerramientasDeTurno(ctx context.Context, turnoID int64, herramientas []string) error {
	if herramientas == nil {
		herramientas = []string{}
	}
	_, err := r.pool.Exec(ctx, `
		update turnos set herramientas = $2 where id = $1`, turnoID, herramientas)
	return err
}

// GuardarLatenciaDeTurno anota cuánto tardó el turno.
func (r *RepoAgentes) GuardarLatenciaDeTurno(ctx context.Context, turnoID int64, ms int) error {
	_, err := r.pool.Exec(ctx, `
		update turnos set latencia_ms = $2 where id = $1`, turnoID, ms)
	return err
}

// ErrNoHayAgentes = la cuenta todavía no tiene ningún agente.
var ErrNoHayAgentes = errors.New("no hay agentes en esta cuenta")
