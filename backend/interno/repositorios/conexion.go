// conexion al pool de Postgres. la primera consulta tras una siesta de Neon
// puede fallar mientras el compute arranca, asi que se reintenta con backoff.
package repositorios

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// el pooler de Neon reutiliza conexiones fisicas y rompe las sentencias
// preparadas (08P01). en modo simple no hay sentencias que reutilizar.
const queryExecSimpleProtocol = pgx.QueryExecModeSimpleProtocol

// AbrirPool crea el pool y comprueba que habla con la base.
// Neon suspende el compute a los 5 min: el primer Ping puede tardar ~2 s y
// devolver timeout, por eso hay 5 intentos en vez de uno.
func AbrirPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var ultimo error

	for intento := 0; intento < 5; intento++ {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil {
			return nil, fmt.Errorf("DATABASE_URL mal formada: %w", err)
		}
		// modo simple: el pooler de Neon recicla conexiones fisicas y rompe
		// las sentencias preparadas con un 08P01
		cfg.ConnConfig.DefaultQueryExecMode = queryExecSimpleProtocol
		cfg.ConnConfig.ConnectTimeout = 10 * time.Second
		cfg.MaxConns = 10
		cfg.MaxConnIdleTime = 30 * time.Second

		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			// Ping despierta el compute si estaba dormido
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}
		ultimo = err

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(500*(intento+1)) * time.Millisecond):
		}
	}

	return nil, fmt.Errorf("neon no respondio tras 5 intentos: %w", ultimo)
}
