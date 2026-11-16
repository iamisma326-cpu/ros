// migraciones embebidas. se aplican en orden alfabetico y cada una queda
// anotada, para que un arranque repetido no las vuelva a ejecutar.
package repositorios

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migraciones/*.sql
var migracionesFS embed.FS

// Aplicar ejecuta las migraciones pendientes. Es idempotente: si el archivo
// ya esta en la tabla de control, se salta.
func Aplicar(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		create table if not exists schema_migrations (
			nombre     text primary key,
			aplicada   timestamptz not null default now()
		)`); err != nil {
		return fmt.Errorf("no pude crear schema_migrations: %w", err)
	}

	nombres, err := fs.Glob(migracionesFS, "migraciones/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(nombres)

	for _, nombre := range nombres {
		var existe bool
		if err := pool.QueryRow(ctx,
			`select exists (select 1 from schema_migrations where nombre = $1)`,
			nombre).Scan(&existe); err != nil {
			return err
		}
		if existe {
			continue
		}

		sql, err := migracionesFS.ReadFile(nombre)
		if err != nil {
			return err
		}

		// una migracion o entra entera o no entra
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("migracion %s fallo: %w", nombre, err)
		}
		if _, err := tx.Exec(ctx, `insert into schema_migrations (nombre) values ($1)`, nombre); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}

	return nil
}
