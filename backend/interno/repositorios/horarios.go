package repositorios

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

// El horario de atención: una fila por dueño.

type RepoHorarios struct{ pool *pgxpool.Pool }

func NuevoRepoHorarios(pool *pgxpool.Pool) *RepoHorarios { return &RepoHorarios{pool: pool} }

func (r *RepoHorarios) Leer(ctx context.Context, ownerID string) (modelos.HorarioDeAtencion, error) {
	h := modelos.HorarioDeAtencion{OwnerID: ownerID, Zona: "America/Lima"}
	err := r.pool.QueryRow(ctx, `
		select owner_id, activo, zona, dias, to_char(desde, 'HH24:MI'), to_char(hasta, 'HH24:MI'), mensaje
		from horario_atencion where owner_id = $1`, ownerID).
		Scan(&h.OwnerID, &h.Activo, &h.Zona, &h.Dias, &h.Desde, &h.Hasta, &h.Mensaje)
	if err == pgx.ErrNoRows {
		return h, nil
	}
	return h, err
}

func (r *RepoHorarios) Guardar(ctx context.Context, h modelos.HorarioDeAtencion) (modelos.HorarioDeAtencion, error) {
	if h.Zona == "" {
		h.Zona = "America/Lima"
	}
	if len(h.Dias) == 0 {
		h.Dias = []int{1, 2, 3, 4, 5}
	}
	if h.Desde == "" {
		h.Desde = "09:00"
	}
	if h.Hasta == "" {
		h.Hasta = "18:00"
	}
	_, err := r.pool.Exec(ctx, `
		insert into horario_atencion (owner_id, activo, zona, dias, desde, hasta, mensaje, actualizado)
		values ($1, $2, $3, $4, $5::time, $6::time, $7, now())
		on conflict (owner_id) do update set
		  activo = excluded.activo, zona = excluded.zona, dias = excluded.dias,
		  desde = excluded.desde, hasta = excluded.hasta, mensaje = excluded.mensaje,
		  actualizado = now()`,
		h.OwnerID, h.Activo, h.Zona, h.Dias, h.Desde, h.Hasta, h.Mensaje)
	if err != nil {
		return modelos.HorarioDeAtencion{}, err
	}
	return r.Leer(ctx, h.OwnerID)
}
