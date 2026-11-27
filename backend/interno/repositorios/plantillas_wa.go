package repositorios

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

// Las plantillas de WhatsApp aprobadas por Meta.

var ErrPlantillaWANoExiste = errors.New("la plantilla no existe")

type RepoPlantillas struct{ pool *pgxpool.Pool }

func NuevoRepoPlantillas(pool *pgxpool.Pool) *RepoPlantillas {
	return &RepoPlantillas{pool: pool}
}

const columnasPlantilla = `
  p.id, p.owner_id, p.nombre, p.idioma, p.categoria, p.cuerpo, p.variables,
  p.estado, p.meta_id, p.creado, p.actualizado`

func leerPlantilla(row pgx.Row) (modelos.PlantillaWhatsApp, error) {
	var p modelos.PlantillaWhatsApp
	err := row.Scan(&p.ID, &p.OwnerID, &p.Nombre, &p.Idioma, &p.Categoria, &p.Cuerpo,
		&p.Variables, &p.Estado, &p.MetaID, &p.Creado, &p.Actualizado)
	return p, err
}

func (r *RepoPlantillas) Listar(ctx context.Context, ownerID string) ([]modelos.PlantillaWhatsApp, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasPlantilla+`
		from mensaje_plantillas p
		where p.owner_id = $1
		order by (p.estado = 'borrador'), p.nombre asc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.PlantillaWhatsApp
	for filas.Next() {
		p, err := leerPlantilla(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, p)
	}
	return lista, filas.Err()
}

func (r *RepoPlantillas) PorID(ctx context.Context, ownerID string, id int64) (modelos.PlantillaWhatsApp, error) {
	p, err := leerPlantilla(r.pool.QueryRow(ctx, `
		select `+columnasPlantilla+` from mensaje_plantillas p
		where p.id = $1 and p.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.PlantillaWhatsApp{}, ErrPlantillaWANoExiste
	}
	return p, err
}

func (r *RepoPlantillas) Crear(ctx context.Context, p modelos.PlantillaWhatsApp) (modelos.PlantillaWhatsApp, error) {
	if p.Idioma == "" {
		p.Idioma = "es"
	}
	if p.Categoria == "" {
		p.Categoria = "UTILITY"
	}
	if p.Estado == "" {
		p.Estado = "borrador"
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into mensaje_plantillas (owner_id, nombre, idioma, categoria, cuerpo, variables, estado)
		values ($1, $2, $3, $4, $5, $6, $7) returning id`,
		p.OwnerID, p.Nombre, p.Idioma, p.Categoria, p.Cuerpo, p.Variables, p.Estado).Scan(&id)
	if err != nil {
		return modelos.PlantillaWhatsApp{}, err
	}
	return r.PorID(ctx, p.OwnerID, id)
}

func (r *RepoPlantillas) Actualizar(ctx context.Context, ownerID string, id int64,
	nombre, cuerpo, categoria, estado string, variables int) (modelos.PlantillaWhatsApp, error) {

	res, err := r.pool.Exec(ctx, `
		update mensaje_plantillas set nombre = $2, cuerpo = $3, categoria = $4,
		  estado = $5, variables = $6, actualizado = now()
		where id = $1 and owner_id = $7`,
		id, nombre, cuerpo, categoria, estado, variables, ownerID)
	if err != nil {
		return modelos.PlantillaWhatsApp{}, err
	}
	if res.RowsAffected() == 0 {
		return modelos.PlantillaWhatsApp{}, ErrPlantillaWANoExiste
	}
	return r.PorID(ctx, ownerID, id)
}

func (r *RepoPlantillas) Borrar(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `delete from mensaje_plantillas where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrPlantillaWANoExiste
	}
	return nil
}
