package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

type RepoMensajes struct {
	pool *pgxpool.Pool
}

func NuevoRepoMensajes(pool *pgxpool.Pool) *RepoMensajes {
	return &RepoMensajes{pool: pool}
}

func (r *RepoMensajes) Guardar(ctx context.Context, m modelos.Mensaje) (int64, bool, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into messages (msg_id, chat_jid, sender_jid, from_me, ts, kind,
		                      texto, caption, quoted_msg_id, reenviado, efimero, ingest_source,
		                      estado)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,
		        case when $4 then 'enviado' else 'recibido' end)
		on conflict (msg_id, chat_jid) do nothing
		returning id`,
		m.MsgID, m.ChatJID, m.AutorJID, m.DesdeMi, m.Momento,
		m.Tipo, nullSiVacio(m.Texto), nullSiVacio(m.Caption),
		nullSiVacio(m.CitaMsgID), m.Reenviado, m.Efimero, m.OrigenDatos,
	).Scan(&id)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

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

// ActualizarEstado avanza el estado de entrega de un mensaje que salio de aqui.
//
// Los recibos de WhatsApp no llegan en orden (uno 'leido' puede adelantar a un
// 'entregado') y ademas se repiten. Por eso el avance se decide en el mismo
// UPDATE, con una escalera: nunca se retrocede y 'leido' gana a todo. Si la
// actualizacion se hiciera en Go, dos recibos simultaneos podrian dejar el
// mensaje en 'entregado' despues de haberlo visto.
func (r *RepoMensajes) ActualizarEstado(ctx context.Context, msgID, chatJID, estado, motivo string) (int64, error) {
	etiqueta, err := r.pool.Exec(ctx, `
		update messages set
		  estado = case
		             when $3 = 'leido' then 'leido'
		             when $3 = 'entregado' then case when estado = 'leido' then estado else 'entregado' end
		             when $3 = 'fallido' then case when estado in ('entregado', 'leido') then estado else 'fallido' end
		             else estado
		           end,
		  error = case when $3 = 'fallido' then nullif($4, '') else error end
		where msg_id = $1 and chat_jid = $2 and from_me`,
		msgID, chatJID, estado, motivo)
	if err != nil {
		return 0, err
	}
	return etiqueta.RowsAffected(), nil
}

func (r *RepoMensajes) ContactoVisto(ctx context.Context, jid string) error {
	_, err := r.pool.Exec(ctx, `
		insert into contacts (jid) values ($1)
		on conflict (jid) do nothing`, jid)
	return err
}

func (r *RepoMensajes) AsegurarConversacion(ctx context.Context, chatJID string) error {
	_, err := r.pool.Exec(ctx, `
		insert into conversations (chat_jid) values ($1)
		on conflict (chat_jid) do nothing`, chatJID)
	return err
}

func nullSiVacio(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type ChatAntiguo struct {
	ChatJID string
	MsgID   string
	DesdeMi bool
	Momento time.Time
}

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

// PorID devuelve un mensaje de un chat por su id interno. Lo usa el reenvío:
// hay que leer el original para volver a mandarlo.
func (r *RepoMensajes) PorID(ctx context.Context, chatJID string, id int64) (modelos.Mensaje, error) {
	var m modelos.Mensaje
	err := r.pool.QueryRow(ctx, `
		select id, msg_id, chat_jid, coalesce(autor_jid, ''), from_me, ts, coalesce(tipo, ''),
		       coalesce(texto, ''), coalesce(caption, ''), coalesce(origen_datos, '')
		from messages where chat_jid = $1 and id = $2`, chatJID, id).
		Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.AutorJID, &m.DesdeMi, &m.Momento, &m.Tipo,
			&m.Texto, &m.Caption, &m.OrigenDatos)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Mensaje{}, errors.New("no existe ese mensaje en el chat")
	}
	return m, err
}
