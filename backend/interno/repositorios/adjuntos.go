package repositorios

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Adjunto struct {
	UUID    string
	OwnerID string
	Nombre  string
	MIME    string
	Tamano  int64
	Creado  time.Time
}

type RepoAdjuntos struct {
	pool *pgxpool.Pool
}

func NuevoRepoAdjuntos(pool *pgxpool.Pool) *RepoAdjuntos {
	return &RepoAdjuntos{pool: pool}
}

func (r *RepoAdjuntos) Crear(ctx context.Context, ownerID, nombre, mime string, datos []byte) (Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var a Adjunto
	err := r.pool.QueryRow(ctx, `
		insert into adjuntos (owner_id, nombre, mime, tamano, datos)
		values ($1, $2, $3, $4, $5)
		returning id::text, owner_id, nombre, mime, tamano, creado`,
		ownerID, nombre, mime, int64(len(datos)), datos).
		Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado)
	return a, err
}

func (r *RepoAdjuntos) PorUUID(ctx context.Context, ownerID, uuid string) (Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var a Adjunto
	err := r.pool.QueryRow(ctx, `
		select id::text, owner_id, nombre, mime, tamano, creado
		from adjuntos
		where owner_id = $1 and id = $2`, ownerID, uuid).
		Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado)
	return a, err
}

func (r *RepoAdjuntos) Datos(ctx context.Context, ownerID, uuid string) (Adjunto, []byte, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var a Adjunto
	var datos []byte
	err := r.pool.QueryRow(ctx, `
		select id::text, owner_id, nombre, mime, tamano, creado, datos
		from adjuntos
		where owner_id = $1 and id = $2`, ownerID, uuid).
		Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado, &datos)
	return a, datos, err
}

func (r *RepoAdjuntos) Varios(ctx context.Context, ownerID string, uuids []string) ([]Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	if len(uuids) == 0 {
		return nil, nil
	}
	filas, err := r.pool.Query(ctx, `
		select id::text, owner_id, nombre, mime, tamano, creado
		from adjuntos
		where owner_id = $1 and id = any($2::uuid[])
		order by creado`, ownerID, uuids)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	porUUID := map[string]Adjunto{}
	for filas.Next() {
		var a Adjunto
		if err := filas.Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado); err != nil {
			return nil, err
		}
		porUUID[a.UUID] = a
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}

	salida := make([]Adjunto, 0, len(porUUID))
	for _, id := range uuids {
		if a, ok := porUUID[id]; ok {
			salida = append(salida, a)
		}
	}
	return salida, nil
}

func (r *RepoAdjuntos) Enlazar(ctx context.Context, ownerID string, mensajeID int64, uuids []string) error {
	if ownerID == "" {
		ownerID = "dueno"
	}
	_, err := r.pool.Exec(ctx, `
		update mensajes_hilo
		set adjuntos = (
			select coalesce(array_agg(id), '{}')
			from adjuntos
			where owner_id = $2 and id = any($3::uuid[])
		)
		where id = $1`, mensajeID, ownerID, uuids)
	return err
}

func (r *RepoAdjuntos) DeMensajes(ctx context.Context, ownerID string, mensajeIDs []int64) (map[int64][]Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	salida := map[int64][]Adjunto{}
	if len(mensajeIDs) == 0 {
		return salida, nil
	}
	filas, err := r.pool.Query(ctx, `
		select m.id, a.id::text, a.owner_id, a.nombre, a.mime, a.tamano, a.creado
		from mensajes_hilo m
		cross join lateral unnest(m.adjuntos) as ref(id)
		join adjuntos a on a.id = ref.id and a.owner_id = $1
		where m.id = any($2::bigint[])
		order by a.creado`, ownerID, mensajeIDs)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	for filas.Next() {
		var mensajeID int64
		var a Adjunto
		if err := filas.Scan(&mensajeID, &a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado); err != nil {
			return nil, err
		}
		salida[mensajeID] = append(salida[mensajeID], a)
	}
	return salida, filas.Err()
}

func (r *RepoAdjuntos) Borrar(ctx context.Context, ownerID, uuid string) (bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	tag, err := r.pool.Exec(ctx, `delete from adjuntos where owner_id = $1 and id = $2`, ownerID, uuid)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
