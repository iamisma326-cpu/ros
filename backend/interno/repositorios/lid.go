package repositorios

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RepoLid struct {
	pool *pgxpool.Pool
}

func NuevoRepoLid(pool *pgxpool.Pool) *RepoLid {
	return &RepoLid{pool: pool}
}

func (r *RepoLid) Guardar(ctx context.Context, lid, pn string) error {
	_, err := r.pool.Exec(ctx, `
		insert into whatsmeow_lid_map (lid, pn)
		values ($1, $2)
		on conflict (lid) do update set pn = excluded.pn`,
		soloUsuario(lid), soloUsuario(pn))
	return err
}

func soloUsuario(jid string) string {
	for i := 0; i < len(jid); i++ {
		if jid[i] == '@' {
			return jid[:i]
		}
	}
	return jid
}
