// Command migrate applies or rolls back database migrations.
//
//	migrate up          apply all pending migrations
//	migrate down [N]    roll back the last N migrations (default 1)
//	migrate status      list migrations and whether they are applied
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"urlshortener/internal/config"
	"urlshortener/internal/database"
	"urlshortener/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: migrate up | down [N] | status")
	}
	dsn := config.DatabaseURLFromEnv()
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL (or DB_HOST and related DB_* variables) is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	m, err := database.NewMigrator(pool, migrations.FS)
	if err != nil {
		return err
	}

	switch args[0] {
	case "up":
		done, err := m.Up(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("applied %d migration(s): %v\n", len(done), done)
	case "down":
		steps := 1
		if len(args) > 1 {
			if steps, err = strconv.Atoi(args[1]); err != nil || steps < 1 {
				return fmt.Errorf("invalid step count %q", args[1])
			}
		}
		done, err := m.Down(ctx, steps)
		if err != nil {
			return err
		}
		fmt.Printf("rolled back %d migration(s): %v\n", len(done), done)
	case "status":
		st, err := m.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range st {
			mark := " "
			if s.Applied {
				mark = "x"
			}
			fmt.Printf("[%s] %06d_%s\n", mark, s.Version, s.Name)
		}
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	return nil
}
