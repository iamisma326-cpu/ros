// repositorio del mapa lid -> numero. whatsmeow ya tiene su propia tabla
// whatsmeow_lid_map, pero esa la maneja la libreria; aqui se usa la suya para
// no duplicar y para que el join de la bandeja siga funcionando.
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

// Guardar escribe en el mapa de whatsmeow. El lid va sin sufijo: es como lo
// guarda la libreria y como lo espera el join de la bandeja.
func (r *RepoLid) Guardar(ctx context.Context, lid, pn string) error {
	_, err := r.pool.Exec(ctx, `
		insert into whatsmeow_lid_map (lid, pn)
		values ($1, $2)
		on conflict (lid) do update set pn = excluded.pn`,
		soloUsuario(lid), soloUsuario(pn))
	return err
}

// soloUsuario quita el sufijo @s.whatsapp.net o @lid
func soloUsuario(jid string) string {
	for i := 0; i < len(jid); i++ {
		if jid[i] == '@' {
			return jid[:i]
		}
	}
	return jid
}
