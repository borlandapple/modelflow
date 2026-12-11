// Package main provides the database migration CLI tool.
//
// Usage:
//
//	go run ./cmd/migrate --action=migrate
//	go run ./cmd/migrate --action=rollback [--steps=1]
//	go run ./cmd/migrate --action=status
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/database"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	action := flag.String("action", "migrate", "Action: migrate | rollback | status")
	steps := flag.Int("steps", 1, "Number of steps for rollback")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	dbCfg := database.Config{
		Host:        cfg.Database.Host,
		Port:        cfg.Database.Port,
		Name:        cfg.Database.Name,
		User:        cfg.Database.User,
		Password:    cfg.Database.Password,
		SSLMode:     cfg.Database.SSLMode,
		MaxOpen:     cfg.Database.MaxOpen,
		MaxIdle:     cfg.Database.MaxIdle,
		MaxLifetime: cfg.Database.MaxLifetime,
	}
	db, err := database.New(dbCfg)
	if err != nil {
		slog.Error("failed to connect database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	ctx := context.Background()

	switch *action {
	case "migrate":
		if err := database.Migrate(ctx, db); err != nil {
			slog.Error("migration failed", "error", err)
			os.Exit(1)
		}
		fmt.Println("✅ Migrations completed successfully.")
	case "rollback":
		if err := database.Rollback(ctx, db, *steps); err != nil {
			slog.Error("rollback failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("✅ Rollback completed (steps=%d).\n", *steps)
	case "status":
		if err := database.Status(ctx, db); err != nil {
			slog.Error("status check failed", "error", err)
			os.Exit(1)
		}
	default:
		fmt.Printf("Unknown action: %s\n", *action)
		flag.Usage()
		os.Exit(1)
	}
}
