package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

type RepoMedia struct {
	pool *pgxpool.Pool
}

func NuevoRepoMedia(pool *pgxpool.Pool) *RepoMedia {
	return &RepoMedia{pool: pool}
}

func (r *RepoMedia) Guardar(ctx context.Context, m modelos.Media) error {
	_, err := r.pool.Exec(ctx, `
		insert into wa_media (msg_id, chat_jid, kind, mime, nombre, tamano)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (msg_id, chat_jid) do update
		set kind  = excluded.kind,
		    mime  = excluded.mime,
		    nombre = case when excluded.nombre <> '' then excluded.nombre
		                  else wa_media.nombre end,
		    tamano = case when excluded.tamano > 0 then excluded.tamano
		                  else wa_media.tamano end`,
		m.MsgID, m.ChatJID, m.Tipo, m.MIME, m.Nombre, m.Tamano)
	return err
}

func (r *RepoMedia) De(ctx context.Context, chatJID, msgID string) (modelos.Media, error) {
	var m modelos.Media
	err := r.pool.QueryRow(ctx, `
		select id, msg_id, chat_jid, kind, mime, nombre, tamano, contenido, descargado, creado
		from wa_media
		where chat_jid = $1 and msg_id = $2`, chatJID, msgID).
		Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.Tipo, &m.MIME, &m.Nombre,
			&m.Tamano, &m.Contenido, &m.Descargado, &m.Creado)
	if err != nil {
		return modelos.Media{}, err
	}
	return m, nil
}

func (r *RepoMedia) DeSinBytes(ctx context.Context, chatJID, msgID string) (modelos.Media, error) {
	var m modelos.Media
	err := r.pool.QueryRow(ctx, `
		select id, msg_id, chat_jid, kind, mime, nombre, tamano, creado
		from wa_media
		where chat_jid = $1 and msg_id = $2`, chatJID, msgID).
		Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.Tipo, &m.MIME, &m.Nombre, &m.Tamano, &m.Creado)
	if err != nil {
		return modelos.Media{}, err
	}
	return m, nil
}

func (r *RepoMedia) Existe(ctx context.Context, chatJID, msgID string) (bool, error) {
	var hay bool
	err := r.pool.QueryRow(ctx, `
		select exists (select 1 from wa_media where chat_jid = $1 and msg_id = $2)`,
		chatJID, msgID).Scan(&hay)
	return hay, err
}

func (r *RepoMedia) GuardarBytes(ctx context.Context, chatJID, msgID string, datos []byte) error {
	if len(datos) == 0 {
		return errors.New("no hay nada que guardar")
	}
	_, err := r.pool.Exec(ctx, `
		update wa_media
		set contenido = $3, descargado = now(),
		    tamano = case when tamano = 0 then $4 else tamano end
		where chat_jid = $1 and msg_id = $2`,
		chatJID, msgID, datos, int64(len(datos)))
	return err
}

func (r *RepoMedia) DelChat(ctx context.Context, chatJID string, limite int) ([]modelos.Media, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select id, msg_id, chat_jid, kind, mime, nombre, tamano, creado
		from wa_media
		where chat_jid = $1
		order by creado desc
		limit $2`, chatJID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]modelos.Media, 0, limite)
	for filas.Next() {
		var m modelos.Media
		if err := filas.Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.Tipo, &m.MIME,
			&m.Nombre, &m.Tamano, &m.Creado); err != nil {
			return nil, err
		}
		salida = append(salida, m)
	}
	return salida, filas.Err()
}

func (r *RepoMedia) Pendientes(ctx context.Context, limite int, tamanoMaximo int64) ([]modelos.Media, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select id, msg_id, chat_jid, kind, mime, nombre, tamano, creado
		from wa_media
		where contenido is null
		  and (tamano = 0 or tamano <= $2)
		order by creado desc
		limit $1`, limite, tamanoMaximo)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]modelos.Media, 0, limite)
	for filas.Next() {
		var m modelos.Media
		if err := filas.Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.Tipo, &m.MIME,
			&m.Nombre, &m.Tamano, &m.Creado); err != nil {
			return nil, err
		}
		salida = append(salida, m)
	}
	return salida, filas.Err()
}

type EstadisticasMedia struct {
	Total       int64
	Descargados int64
	BytesTotal  int64
}

func (r *RepoMedia) Estadisticas(ctx context.Context) (EstadisticasMedia, error) {
	var e EstadisticasMedia
	err := r.pool.QueryRow(ctx, `
		select count(*),
		       count(*) filter (where contenido is not null),
		       coalesce(sum(tamano), 0)
		from wa_media`).Scan(&e.Total, &e.Descargados, &e.BytesTotal)
	return e, err
}

var ErrSinTabla = errors.New("wa_media no existe")

func EsNoExiste(err error) bool {
	return err != nil && (errors.Is(err, pgx.ErrNoRows) || tieneCodigo(err, "42P01"))
}

func tieneCodigo(err error, codigo string) bool {
	type conCodigo interface{ SQLState() string }
	var c conCodigo
	if errors.As(err, &c) {
		return c.SQLState() == codigo
	}
	return false
}

var momentoDe = func() time.Time { return time.Now().UTC() }
