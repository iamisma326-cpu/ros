// memoria: lo que el agente sabe del dueno y no quiere volver a preguntar.
//
// una nota es un par (area, slug) con un texto. el slug es la identidad: si
// vuelve a aprender lo mismo con el mismo slug, actualiza en vez de duplicar.
package repositorios

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

// ErrMemoriaNoExiste la devuelve Archivar cuando no habia nada que archivar.
var ErrMemoriaNoExiste = errors.New("esa nota no existe")

// GuardarMemoria escribe una nota: la crea, o actualiza la que ya esta activa
// con el mismo (owner, area, slug).
//
// el upsert usa el indice parcial memoria_activa. asi "aprender lo mismo dos
// veces" no llena la tabla de duplicados, que es el fallo tipico de un
// agente que escribe memoria.
func (r *RepoAgente) GuardarMemoria(ctx context.Context, m modelos.Memoria) (int64, error) {
	if m.OwnerID == "" {
		m.OwnerID = "dueno"
	}
	if m.Estado == "" {
		m.Estado = modelos.MemoriaDicha
	}

	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into memoria (owner_id, area, slug, texto, estado)
		values ($1, $2, $3, $4, $5)
		on conflict (owner_id, area, slug) where archivada_en is null
		do update set texto = excluded.texto,
		              estado = excluded.estado,
		              actualizada = now()
		returning id`,
		m.OwnerID, m.Area, m.Slug, m.Texto, m.Estado).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("guardar memoria: %w", err)
	}
	return id, nil
}

// BuscarMemoria encuentra notas por texto, area o ambos.
//
// no es busqueda semantica: es ILIKE sobre texto y slug. con cientos de notas
// es correcto y no necesita extensiones; cuando duela, se cambia a pgvector
// sin tocar el contrato de la herramienta.
func (r *RepoAgente) BuscarMemoria(ctx context.Context, ownerID, consulta, area string, limite int) ([]modelos.Memoria, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	if ownerID == "" {
		ownerID = "dueno"
	}

	// un solo SQL con filtros opcionales: evita cuatro variantes casi iguales
	filas, err := r.pool.Query(ctx, `
		select id, owner_id, area, slug, texto, estado, creada, actualizada
		from memoria
		where owner_id = $1
		  and archivada_en is null
		  and ($2 = '' or area = $2)
		  and ($3 = '' or texto ilike '%' || $3 || '%' or slug ilike '%' || $3 || '%')
		order by area, actualizada desc
		limit $4`, ownerID, area, strings.TrimSpace(consulta), limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := []modelos.Memoria{}
	for filas.Next() {
		var m modelos.Memoria
		if err := filas.Scan(&m.ID, &m.OwnerID, &m.Area, &m.Slug, &m.Texto,
			&m.Estado, &m.Creada, &m.Actualizada); err != nil {
			return nil, err
		}
		salida = append(salida, m)
	}
	return salida, filas.Err()
}

// ArchivarMemoria marca una nota como archivada. no la borra: el dueno puede
// equivocarse al decir "olvida eso", y un borrado fisico no tiene vuelta.
func (r *RepoAgente) ArchivarMemoria(ctx context.Context, ownerID, area, slug, motivo, por string) error {
	if ownerID == "" {
		ownerID = "dueno"
	}
	if por == "" {
		por = "agente"
	}

	tag, err := r.pool.Exec(ctx, `
		update memoria
		set archivada_en = now(), motivo_archivo = $4, archivada_por = $5
		where owner_id = $1 and area = $2 and slug = $3 and archivada_en is null`,
		ownerID, area, slug, motivo, por)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMemoriaNoExiste
	}
	return nil
}

// MemoriaDeArea lista todas las notas activas de un area.
func (r *RepoAgente) MemoriaDeArea(ctx context.Context, ownerID, area string) ([]modelos.Memoria, error) {
	return r.BuscarMemoria(ctx, ownerID, "", area, 100)
}

// ContarMemoria dice cuantas notas activas hay por area. sirve para que el
// agente sepa si ya sabe algo de un tema antes de preguntar.
func (r *RepoAgente) ContarMemoria(ctx context.Context, ownerID string) (map[string]int, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select area, count(*) from memoria
		where owner_id = $1 and archivada_en is null
		group by area`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	porArea := map[string]int{}
	for filas.Next() {
		var area string
		var n int
		if err := filas.Scan(&area, &n); err != nil {
			return nil, err
		}
		porArea[area] = n
	}
	return porArea, filas.Err()
}

// MemoriaNota devuelve una nota concreta, o ErrMemoriaNoExiste.
func (r *RepoAgente) MemoriaNota(ctx context.Context, ownerID, area, slug string) (modelos.Memoria, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var m modelos.Memoria
	err := r.pool.QueryRow(ctx, `
		select id, owner_id, area, slug, texto, estado, creada, actualizada
		from memoria
		where owner_id = $1 and area = $2 and slug = $3 and archivada_en is null`,
		ownerID, area, slug).
		Scan(&m.ID, &m.OwnerID, &m.Area, &m.Slug, &m.Texto, &m.Estado, &m.Creada, &m.Actualizada)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrMemoriaNoExiste
	}
	return m, err
}

// RestaurarMemoria devuelve una nota archivada a la memoria viva.
//
// desarchivar y no insertar: el texto sigue en la fila y volver a escribirlo
// perderia la fecha original, que es lo que dice cuanto hace que se sabe.
func (r *RepoAgente) RestaurarMemoria(ctx context.Context, ownerID, area, slug string) error {
	if ownerID == "" {
		ownerID = "dueno"
	}

	tag, err := r.pool.Exec(ctx, `
		update memoria
		set archivada_en = null, archivada_por = null, motivo_archivo = null
		where owner_id = $1 and area = $2 and slug = $3`,
		ownerID, area, slug)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMemoriaNoExiste
	}
	return nil
}

// OlvidarMemoria borra la fila. Solo tiene sentido sobre una nota ya
// archivada: olvidar algo vivo seria un borrado sin vuelta atras disfrazado de
// limpieza.
func (r *RepoAgente) OlvidarMemoria(ctx context.Context, ownerID, area, slug string) error {
	if ownerID == "" {
		ownerID = "dueno"
	}

	tag, err := r.pool.Exec(ctx, `
		delete from memoria
		where owner_id = $1 and area = $2 and slug = $3 and archivada_en is not null`,
		ownerID, area, slug)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMemoriaNoExiste
	}
	return nil
}
