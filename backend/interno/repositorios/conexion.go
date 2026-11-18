package repositorios

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const queryExecSimpleProtocol = pgx.QueryExecModeSimpleProtocol

func AbrirPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var ultimo error

	for intento := 0; intento < 5; intento++ {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil {
			return nil, fmt.Errorf("DATABASE_URL mal formada: %w", err)
		}
		cfg.ConnConfig.DefaultQueryExecMode = queryExecSimpleProtocol
		cfg.ConnConfig.ConnectTimeout = 10 * time.Second
		cfg.MaxConns = 10
		cfg.MaxConnIdleTime = 30 * time.Second

		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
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
