package repositorios

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RepoPreferencias struct{ pool *pgxpool.Pool }

func NuevoRepoPreferencias(pool *pgxpool.Pool) *RepoPreferencias {
	return &RepoPreferencias{pool: pool}
}

func (r *RepoPreferencias) Obtener(ctx context.Context) (map[string]any, error) {
	var datos map[string]any
	err := r.pool.QueryRow(ctx, `select datos from preferencias where id = 1`).Scan(&datos)
	if err != nil {
		return nil, err
	}
	if datos == nil {
		datos = map[string]any{}
	}
	return datos, nil
}

func (r *RepoPreferencias) Actualizar(ctx context.Context, cambio map[string]any) (map[string]any, error) {
	bruto, err := json.Marshal(cambio)
	if err != nil {
		return nil, err
	}

	var datos map[string]any
	err = r.pool.QueryRow(ctx, `
		insert into preferencias (id, datos, actualizado)
		values (1, $1::jsonb, now())
		on conflict (id) do update set
			datos = preferencias.datos || excluded.datos,
			actualizado = now()
		returning datos`, string(bruto)).Scan(&datos)
	if err != nil {
		return nil, err
	}
	if datos == nil {
		datos = map[string]any{}
	}
	return datos, nil
}
