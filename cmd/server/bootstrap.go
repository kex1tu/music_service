package main

import (
	"context"
	"flag"
	"fmt"

	"music-manager/internal/config"
	"music-manager/internal/db"
	"music-manager/internal/features/accounts"
)

func runBootstrapAdmin(args []string) error {
	flags := flag.NewFlagSet("bootstrap-admin", flag.ContinueOnError)
	email := flags.String("email", "", "email address for the first administrator")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *email == "" {
		return fmt.Errorf("usage: music-manager bootstrap-admin --email admin@example.com")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if cfg.AdminPasswordHash == "" {
		return fmt.Errorf("ADMIN_PASSWORD_HASH must use mm-sha256-bcrypt-v1 format for the one-time bootstrap command")
	}
	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("open SQLite database: %w", err)
	}
	defer database.Close()

	user, err := accounts.NewRepository(database.Conn()).BootstrapAdmin(context.Background(), *email, cfg.AdminPasswordHash)
	if err != nil {
		return fmt.Errorf("bootstrap administrator: %w", err)
	}
	fmt.Printf("Created first administrator %s (id %s); legacy download jobs assigned.\n", user.Email, user.ID)
	return nil
}
