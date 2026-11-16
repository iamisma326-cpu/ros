// repositorio de mensajes. el on conflict es la defensa contra los duplicados
// que whatsapp reenvia al reconectar (HistorySync y el retry buffer).
package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"crm-wa/backend/interno/modelos"
)

type RepoMensajes struct {
	pool *pgxpool.Pool
}

func NuevoRepoMensajes(pool *pgxpool.Pool) *RepoMensajes {
	return &RepoMensajes{pool: pool}
}

// Guardar ignora duplicados y devuelve el id insertado. id=0 y nuevo=false
// significa que ya existía: no hay que emitirlo por SSE otra vez.
func (r *RepoMensajes) Guardar(ctx context.Context, m modelos.Mensaje) (int64, bool, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into messages (msg_id, chat_jid, sender_jid, from_me, ts, kind,
		                      texto, caption, quoted_msg_id, reenviado, efimero, ingest_source)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		on conflict (msg_id, chat_jid) do nothing
		returning id`,
		m.MsgID, m.ChatJID, m.AutorJID, m.DesdeMi, m.Momento,
		m.Tipo, nullSiVacio(m.Texto), nullSiVacio(m.Caption),
		nullSiVacio(m.CitaMsgID), m.Reenviado, m.Efimero, m.OrigenDatos,
	).Scan(&id)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil // ya existia
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// Hilo devuelve los mensajes de un chat, los más nuevos primero.
// El límite es obligatorio: un hilo puede tener miles.
func (r *RepoMensajes) Hilo(ctx context.Context, chatJID string, limite int) ([]modelos.Mensaje, error) {
	if limite <= 0 || limite > 500 {
		limite = 50
	}

	filas, err := r.pool.Query(ctx, `
		select id, msg_id, chat_jid, sender_jid, from_me, ts, kind,
		       coalesce(texto,''), coalesce(caption,''), coalesce(quoted_msg_id,''),
		       reenviado, efimero, ingest_source
		from messages
		where chat_jid = $1
		order by ts desc
		limit $2`, chatJID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	// nunca nil: un slice nil se serializa como null y el frontend no puede
	// iterar null. vacio debe ser [] en el json.
	salida := make([]modelos.Mensaje, 0, 16)
	for filas.Next() {
		var m modelos.Mensaje
		if err := filas.Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.AutorJID, &m.DesdeMi,
			&m.Momento, &m.Tipo, &m.Texto, &m.Caption, &m.CitaMsgID,
			&m.Reenviado, &m.Efimero, &m.OrigenDatos); err != nil {
			return nil, err
		}
		salida = append(salida, m)
	}
	return salida, filas.Err()
}

// ContactoVisto garantiza que el contacto exista para que la bandeja tenga
// nombre que mostrar. No pisa datos: sólo rellena si falta.
func (r *RepoMensajes) ContactoVisto(ctx context.Context, jid string) error {
	_, err := r.pool.Exec(ctx, `
		insert into contacts (jid) values ($1)
		on conflict (jid) do nothing`, jid)
	return err
}

// AsegurarConversacion hace lo mismo con el hilo.
func (r *RepoMensajes) AsegurarConversacion(ctx context.Context, chatJID string) error {
	_, err := r.pool.Exec(ctx, `
		insert into conversations (chat_jid) values ($1)
		on conflict (chat_jid) do nothing`, chatJID)
	return err
}

// nullSiVacio evita guardar cadenas vacias como texto vacio en la base
func nullSiVacio(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ChatAntiguo es el ancla para pedir historial: el mensaje mas viejo que hay
// guardado de un chat. whatsapp devuelve los anteriores a este.
type ChatAntiguo struct {
	ChatJID string
	MsgID   string
	DesdeMi bool
	Momento time.Time
}

// ChatsParaExportar devuelve un ancla por chat: la del mensaje mas viejo.
//
// el cochce de "mas viejo" y "mas reciente" es lo que permite paginar hacia
// atras: pedir anteriores al mas viejo y, cuando entra el bloque, volver a
// pedir. si se usara el mas reciente se pediria siempre el mismo tramo.
func (r *RepoMensajes) ChatsParaExportar(ctx context.Context) ([]ChatAntiguo, error) {
	filas, err := r.pool.Query(ctx, `
		select distinct on (chat_jid) chat_jid, msg_id, from_me, ts
		from messages
		order by chat_jid, ts asc`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]ChatAntiguo, 0, 16)
	for filas.Next() {
		var c ChatAntiguo
		if err := filas.Scan(&c.ChatJID, &c.MsgID, &c.DesdeMi, &c.Momento); err != nil {
			return nil, err
		}
		salida = append(salida, c)
	}
	return salida, filas.Err()
}
