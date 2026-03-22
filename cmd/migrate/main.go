package main

import (
	"context"
	"log"
	"os"

	"turbolink/internal/repository"
)

func main() {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		log.Fatal("POSTGRES_DSN is required")
	}

	if err := repository.RunMigrations(context.Background(), dsn, "./migrations"); err != nil {
		log.Fatalf("run migrations: %v", err)
	}
}
