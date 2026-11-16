// avisos por preferences: lo minimo para no repetir un aviso cada dia.
package repositorios

import (
	"context"
)

// AvisoTopeEnviado dice si ya se aviso hoy del tope de gasto.
//
// la fecha se guarda con el dia del dueño, no el del servidor: si se guardara
// en GMT el aviso se repetiria o se perderia cada noche.
func (r *RepoAgente) AvisoTopeEnviado(ctx context.Context, clave, zona string) (bool, error) {
	var hoy string
	err := r.pool.QueryRow(ctx,
		`select to_char(now() at time zone $1, 'YYYY-MM-DD')`, zona).Scan(&hoy)
	if err != nil {
		return false, err
	}

	// valor es jsonb: se guarda la fecha como cadena json
	var guardado string
	err = r.pool.QueryRow(ctx,
		`select trim(both '"' from valor::text) from preferences where clave = $1`,
		clave).Scan(&guardado)
	if err != nil {
		return false, nil // sin aviso previo: no es un error
	}
	return guardado == hoy, nil
}

// MarcarAvisoTope apunta que hoy ya se aviso.
func (r *RepoAgente) MarcarAvisoTope(ctx context.Context, clave, zona string) error {
	_, err := r.pool.Exec(ctx, `
		insert into preferences (clave, valor, actualizada)
		values ($1, to_jsonb(to_char(now() at time zone $2, 'YYYY-MM-DD')), now())
		on conflict (clave) do update set valor = excluded.valor, actualizada = now()`,
		clave, zona)
	return err
}
