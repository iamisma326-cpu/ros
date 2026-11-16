// repositorio de la configuracion de canales. no guarda la sesion de
// whatsapp: eso lo hace whatsmeow en sus propias tablas.
package repositorios

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Canal struct {
	Proveedor       string
	Habilitado      bool
	Modo            string
	EnlaceModo      string
	NumeroPermitido string
}

type RepoCanales struct{ pool *pgxpool.Pool }

func NuevoRepoCanales(pool *pgxpool.Pool) *RepoCanales { return &RepoCanales{pool: pool} }

// Obtener devuelve la configuracion o una vacia. no tener fila no es un error:
// es un canal que nunca se configuro.
func (r *RepoCanales) Obtener(ctx context.Context, proveedor string) (Canal, error) {
	var c Canal
	err := r.pool.QueryRow(ctx, `
		select proveedor, habilitado, modo, coalesce(enlace_modo, ''), coalesce(numero_permitido, '')
		from canales where proveedor = $1`, proveedor).
		Scan(&c.Proveedor, &c.Habilitado, &c.Modo, &c.EnlaceModo, &c.NumeroPermitido)
	if errors.Is(err, pgx.ErrNoRows) {
		return Canal{Proveedor: proveedor, Modo: "linked"}, nil
	}
	if err != nil {
		return Canal{}, err
	}
	return c, nil
}

func (r *RepoCanales) Guardar(ctx context.Context, c Canal) error {
	_, err := r.pool.Exec(ctx, `
		insert into canales (proveedor, habilitado, modo, enlace_modo, numero_permitido, actualizado)
		values ($1, $2, $3, nullif($4, ''), nullif($5, ''), now())
		on conflict (proveedor) do update set
			habilitado = excluded.habilitado,
			modo = excluded.modo,
			enlace_modo = excluded.enlace_modo,
			numero_permitido = excluded.numero_permitido,
			actualizado = now()`,
		c.Proveedor, c.Habilitado, c.Modo, c.EnlaceModo, c.NumeroPermitido)
	return err
}

func (r *RepoCanales) Borrar(ctx context.Context, proveedor string) error {
	_, err := r.pool.Exec(ctx, `delete from canales where proveedor = $1`, proveedor)
	return err
}
