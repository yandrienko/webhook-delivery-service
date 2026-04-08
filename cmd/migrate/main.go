package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"
)

const (
	defaultDatabaseURL = "postgres://webhooks:webhooks@localhost:5432/webhooks?sslmode=disable"
	defaultMigrations  = "db/migrations"
)

func main() {
	if err := loadDotenv(); err != nil {
		log.Fatalf("load .env: %v", err)
	}

	if len(os.Args) < 2 {
		usageAndExit("missing command")
	}

	command := strings.TrimSpace(os.Args[1])
	switch command {
	case "up", "down", "status", "reset":
		if err := runDBCommand(command); err != nil {
			log.Fatalf("migrate %s: %v", command, err)
		}
	case "create":
		if len(os.Args) < 3 || strings.TrimSpace(os.Args[2]) == "" {
			usageAndExit("create requires a migration name")
		}
		if err := goose.Create(nil, migrationsDir(), os.Args[2], "sql"); err != nil {
			log.Fatalf("migrate create: %v", err)
		}
	case "help", "-h", "--help":
		printUsage()
	default:
		usageAndExit(fmt.Sprintf("unknown command %q", command))
	}
}

func runDBCommand(command string) error {
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set dialect: %w", err)
	}

	db, err := sql.Open("pgx", databaseURL())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	switch command {
	case "up":
		return goose.UpContext(ctx, db, migrationsDir())
	case "down":
		return goose.DownContext(ctx, db, migrationsDir())
	case "status":
		return goose.StatusContext(ctx, db, migrationsDir())
	case "reset":
		return goose.ResetContext(ctx, db, migrationsDir())
	default:
		return fmt.Errorf("unsupported command %q", command)
	}
}

func databaseURL() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}
	return defaultDatabaseURL
}

func migrationsDir() string {
	if value := os.Getenv("MIGRATIONS_DIR"); value != "" {
		return value
	}
	return defaultMigrations
}

func loadDotenv() error {
	err := godotenv.Load(".env")
	if err == nil {
		return nil
	}
	if os.IsNotExist(err) {
		return nil
	}
	return fmt.Errorf("load .env: %w", err)
}

func usageAndExit(message string) {
	fmt.Fprintln(os.Stderr, message)
	printUsage()
	os.Exit(2)
}

func printUsage() {
	fmt.Println("usage: go run ./cmd/migrate <up|down|status|reset|create NAME>")
}
