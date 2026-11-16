// repositorio de adjuntos: los bytes que el dueno sube al chat.
//
// la fila guarda el archivo entero. no hay disco ni bucket: railway no tiene
// volumen persistente y la base ya es la unica pieza que sobrevive a un
// redespliegue. el tope de tamano se aplica en el controlador, no aqui.
package repositorios

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Adjunto es un archivo subido por el dueno, sin los bytes.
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

// Crear guarda los bytes y devuelve la fila sin volver a leerlos.
func (r *RepoAdjuntos) Crear(ctx context.Context, ownerID, nombre, mime string, datos []byte) (Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var a Adjunto
	err := r.pool.QueryRow(ctx, `
		insert into adjuntos (owner_id, nombre, mime, tamano, datos)
		values ($1, $2, $3, $4, $5)
		returning uuid::text, owner_id, nombre, mime, tamano, creado`,
		ownerID, nombre, mime, int64(len(datos)), datos).
		Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado)
	return a, err
}

// PorUUID devuelve los metadatos de un adjunto del dueno.
func (r *RepoAdjuntos) PorUUID(ctx context.Context, ownerID, uuid string) (Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var a Adjunto
	err := r.pool.QueryRow(ctx, `
		select uuid::text, owner_id, nombre, mime, tamano, creado
		from adjuntos
		where owner_id = $1 and id = $2`, ownerID, uuid).
		Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado)
	return a, err
}

// Datos baja los bytes. Se llama al abrir el archivo, no al listar: una foto
// que nadie mira no debe viajar en cada carga del historial.
func (r *RepoAdjuntos) Datos(ctx context.Context, ownerID, uuid string) (Adjunto, []byte, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var a Adjunto
	var datos []byte
	err := r.pool.QueryRow(ctx, `
		select uuid::text, owner_id, nombre, mime, tamano, creado, datos
		from adjuntos
		where owner_id = $1 and id = $2`, ownerID, uuid).
		Scan(&a.UUID, &a.OwnerID, &a.Nombre, &a.MIME, &a.Tamano, &a.Creado, &datos)
	return a, datos, err
}

// Varios devuelve los metadatos de una lista, en el orden pedido y saltando los
// que ya no existen. Es lo que usa /api/uploads/renew: la interfaz lo llama al
// reabrir un borrador y necesita saber cuales sobrevivieron.
func (r *RepoAdjuntos) Varios(ctx context.Context, ownerID string, uuids []string) ([]Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	if len(uuids) == 0 {
		return nil, nil
	}
	filas, err := r.pool.Query(ctx, `
		select uuid::text, owner_id, nombre, mime, tamano, creado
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

	// el orden lo manda el cliente: el mensaje muestra los adjuntos en el orden
	// en que los eligio, no en el que los devolvio la base
	salida := make([]Adjunto, 0, len(porUUID))
	for _, id := range uuids {
		if a, ok := porUUID[id]; ok {
			salida = append(salida, a)
		}
	}
	return salida, nil
}

// EnlazarDeja enlaza adjuntos a un mensaje del hilo. Solo se enlazan los que
// son del dueno y solo si el mensaje es suyo: un adjunto de otro mensaje no se
// cuelga de este.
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

// DeMensajes devuelve los adjuntos de varios mensajes a la vez, para no hacer
// una consulta por globo al pintar el hilo.
func (r *RepoAdjuntos) DeMensajes(ctx context.Context, ownerID string, mensajeIDs []int64) (map[int64][]Adjunto, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	salida := map[int64][]Adjunto{}
	if len(mensajeIDs) == 0 {
		return salida, nil
	}
	filas, err := r.pool.Query(ctx, `
		select m.id, a.uuid::text, a.owner_id, a.nombre, a.mime, a.tamano, a.creado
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

// Borrar quita un adjunto del dueno.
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
