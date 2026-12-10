package db

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"time"

	_ "github.com/lib/pq"
)

func ConnectPostgres() (*sql.DB, error) {
	connStr := fmt.Sprintf(
		"host=%s port=5432 user=%s password=%s dbname=%s sslmode=disable",
		getEnv("POSTGRES_HOST", "postgres"),
		getEnv("POSTGRES_USER", "ticketera"),
		getEnv("POSTGRES_PASSWORD", "ticketera_pass"),
		getEnv("POSTGRES_DB", "ticketera_db"),
	)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}
	// Pool acotado: una ráfaga de solicitudes hace cola en el pool en vez de agotar
	// max_connections de Postgres ("too many clients"). Configurable con POSTGRES_MAX_CONNS.
	max, err := strconv.Atoi(getEnv("POSTGRES_MAX_CONNS", "25"))
	if err != nil || max < 1 {
		max = 25
	}
	db.SetMaxOpenConns(max)
	db.SetMaxIdleConns(max)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
