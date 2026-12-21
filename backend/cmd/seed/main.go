package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"

	"my-ple-backend/db"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if len(os.Args) > 1 {
		dbURL = os.Args[1]
	}
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required. Example: go -C backend run ./cmd/seed 'postgres://postgres:PASSWORD@localhost:5432/my_ple?sslmode=disable'")
		os.Exit(1)
	}
	conn, err := sql.Open("pgx", dbURL)
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	if err := conn.Ping(); err != nil {
		fmt.Fprintln(os.Stderr, "Database connection failed:", err)
		os.Exit(1)
	}

	password := os.Getenv("SEED_ADMIN_PASSWORD")
	if len(password) < 8 {
		fmt.Fprintln(os.Stderr, "SEED_ADMIN_PASSWORD is required (minimum 8 characters).")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	result, err := conn.ExecContext(context.Background(), `
		INSERT INTO users (id, name, email, role_id, username, password_hash)
		SELECT $1, 'Administrator', 'elramaferdian@gmail.com', id, 'admin', $2
		FROM roles WHERE LOWER(name) = 'admin'
		ON CONFLICT (username) DO NOTHING`,
		db.NewID(), string(hash))
	if err != nil {
		panic(err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		fmt.Println("Admin account already exists or Admin role not found; no changes made.")
		return
	}
	fmt.Println("Admin account seeded.")
}
