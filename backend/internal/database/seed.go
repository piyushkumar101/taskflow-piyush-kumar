package database

import (
	"context"
	"fmt"
	"io/fs"

	dbassets "github.com/piyus/taskflow-piyus/backend/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

func RunSeed(ctx context.Context, pool *pgxpool.Pool) error {
	seedsFS, err := fs.Sub(dbassets.Files, "seeds")
	if err != nil {
		return fmt.Errorf("load seeds fs: %w", err)
	}

	seedSQL, err := fs.ReadFile(seedsFS, "001_seed.sql")
	if err != nil {
		return fmt.Errorf("read seed file: %w", err)
	}

	if _, err := pool.Exec(ctx, string(seedSQL)); err != nil {
		return fmt.Errorf("run seed sql: %w", err)
	}

	return nil
}
