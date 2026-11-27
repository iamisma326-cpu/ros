package repositorios

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

// Las consultas de las reglas de los agentes: quién atiende una conversación
// recién llegada, y las pruebas del panel.
//
// Están aparte de agentes.go porque no hablan de la administración de los
// agentes sino de lo que pasa cuando entra un mensaje.

// ConversacionParaEnrutar es lo que las reglas necesitan saber de un chat:
// si ya tiene agente (un agente asignado a mano manda sobre las reglas) y qué
// etiquetas lleva (una etiqueta también puede activar un agente).
type ConversacionParaEnrutar struct {
	Existe    bool
	AgenteID  *int64
	Etiquetas []string
}

// ConversacionParaEnrutar lee el estado de una conversación. Si todavía no
// existe no es un error: el mensaje puede ser el primero de ese chat.
func (r *RepoAgentes) ConversacionParaEnrutar(ctx context.Context, chatJID string) (ConversacionParaEnrutar, error) {
	var c ConversacionParaEnrutar
	err := r.pool.QueryRow(ctx, `
		select agente_id, etiquetas from conversations where chat_jid = $1`, chatJID).
		Scan(&c.AgenteID, &c.Etiquetas)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConversacionParaEnrutar{}, nil
	}
	if err != nil {
		return ConversacionParaEnrutar{}, err
	}
	c.Existe = true
	return c, nil
}

// CandidatosParaEnrutar devuelve los agentes activos con su versión
// publicada, en el orden en que se evalúan: más prioridad primero y, a igual
// prioridad, el más viejo. Un agente pausado, archivado o sin versión
// publicada no es candidato: no puede contestar, así que no puede activarse.
func (r *RepoAgentes) CandidatosParaEnrutar(ctx context.Context, ownerID string) ([]modelos.Agente, error) {
	filas, err := r.pool.Query(ctx, `
		select id from agentes
		where owner_id = $1 and estado = 'activo' and publicado_id is not null
		order by prioridad desc, id asc`, ownerID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for filas.Next() {
		var id int64
		if err := filas.Scan(&id); err != nil {
			filas.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	salida := make([]modelos.Agente, 0, len(ids))
	for _, id := range ids {
		a, err := r.PorID(ctx, ownerID, id)
		if err != nil {
			if errors.Is(err, ErrAgenteNoExiste) {
				continue
			}
			return nil, err
		}
		version, err := r.VersionPublicada(ctx, id)
		if err != nil {
			if errors.Is(err, ErrVersionNoExiste) {
				continue
			}
			return nil, err
		}
		a.VersionPublicada = &version
		salida = append(salida, a)
	}
	return salida, nil
}

// PruebaDe es el identificador del chat donde viven los turnos de prueba de
// un agente. No es un chat de verdad: no tiene mensajes ni contactos y no
// aparece en la bandeja.
func PruebaDe(agenteID int64) string { return fmt.Sprintf("prueba:%d", agenteID) }

// HiloDePrueba devuelve (creando si hace falta) el hilo donde se guardan las
// pruebas de un agente. El canal es «prueba» para que ninguna consulta de
// canal real lo confunda con una conversación.
func (r *RepoAgentes) HiloDePrueba(ctx context.Context, ownerID string, agenteID int64) (modelos.Hilo, error) {
	var h modelos.Hilo
	var uuidRaw uuid.UUID
	err := r.pool.QueryRow(ctx, `
		insert into hilos (owner_id, chat_jid, canal, titulo)
		values ($1, $2, 'prueba', 'Pruebas del agente')
		on conflict (owner_id, chat_jid) do update set actualizado = now()
		returning id, uuid, owner_id, chat_jid, canal, titulo, pausado, creado, actualizado`,
		ownerID, PruebaDe(agenteID)).
		Scan(&h.ID, &uuidRaw, &h.OwnerID, &h.ChatJID, &h.Canal, &h.Titulo, &h.Pausado,
			&h.Creado, &h.Actualizado)
	h.UUID = uuidRaw
	return h, err
}

// GuardarTurnoDeSugerencia archiva una sugerencia como turno manual del hilo
// del chat. Va como 'manual' y no como 'prueba' porque el gasto es real: si
// contara como prueba, el panel diría que el mes costó menos de lo que costó.
func (r *RepoAgentes) GuardarTurnoDeSugerencia(ctx context.Context, ownerID string,
	idHilo int64, p modelos.TurnoDePrueba) (int64, error) {

	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into turnos (
		  hilo_id, origen, source_id, instruccion, estado, respuesta, error,
		  tokens_entrada, tokens_salida, coste_usd, canal,
		  agente_id, version_id, version_numero, latencia_ms, herramientas,
		  empezado, terminado)
		values ($1, 'manual', '', $2, 'done', $3, '', $4, $5, $6, 'web',
		        $7, $8, $9, $10, '{}', now(), now())
		returning id`,
		idHilo, p.Instruccion, p.Respuesta, p.TokensEntrada, p.TokensSalida, p.CosteUSD,
		p.AgenteID, p.VersionID, p.VersionNumero, p.LatenciaMs).Scan(&id)
	return id, err
}

// GuardarTurnoDePrueba escribe la prueba como un turno terminado, con su
// traza. Se guarda para poder comparar dos versiones del mismo agente; el
// origen «prueba» es lo que impide que cuente como gasto.
func (r *RepoAgentes) GuardarTurnoDePrueba(ctx context.Context, ownerID string, idHilo int64,
	p modelos.TurnoDePrueba) (int64, error) {

	herramientas := p.Herramientas
	if herramientas == nil {
		herramientas = []string{}
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into turnos (
		  hilo_id, origen, source_id, instruccion, estado, respuesta, error,
		  tokens_entrada, tokens_salida, coste_usd, canal,
		  agente_id, version_id, version_numero, latencia_ms, herramientas,
		  empezado, terminado)
		values ($1, 'prueba', '', $2, 'done', $3, $4, $5, $6, $7, 'prueba',
		        $8, $9, $10, $11, $12, now(), now())
		returning id`,
		idHilo, p.Instruccion, p.Respuesta, p.Error, p.TokensEntrada, p.TokensSalida,
		p.CosteUSD, p.AgenteID, p.VersionID, p.VersionNumero, p.LatenciaMs, herramientas).
		Scan(&id)
	if err != nil {
		return 0, err
	}

	// La traza se guarda igual que la de un turno real: es lo que hace que la
	// prueba sirva para comparar y no solo para mirar.
	for _, e := range p.Eventos {
		if _, err := r.pool.Exec(ctx, `
			insert into eventos_turno (turno_id, tipo, herramienta, contenido, datos)
			values ($1, $2, $3, $4, $5)`,
			id, e.Tipo, e.Herramienta, e.Contenido, e.Datos); err != nil {
			return id, err
		}
	}
	return id, nil
}
