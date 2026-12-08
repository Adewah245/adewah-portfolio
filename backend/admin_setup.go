package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"os"
	"strings"
	"time"

	"adewah-portfolio/backend/config"
	"adewah-portfolio/backend/database"
	"adewah-portfolio/backend/model"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func setupInitialAdmin(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL must be configured before setting up the administrator")
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("administrator setup requires an interactive terminal")
	}
	openCtx, cancelOpen := context.WithTimeout(context.Background(), 20*time.Second)
	store, err := database.Open(openCtx, cfg.DatabaseURL, logger)
	cancelOpen()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			logger.Error("close database after administrator setup", "error", err)
		}
	}()

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Administrator email: ")
	email, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read administrator email: %w", err)
	}
	email = strings.TrimSpace(strings.ToLower(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return errors.New("enter a valid email address")
	}

	fmt.Print("Administrator password (6-14 characters): ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	defer wipe(password)
	fmt.Println()
	if err != nil {
		return fmt.Errorf("read administrator password: %w", err)
	}
	fmt.Print("Confirm administrator password: ")
	confirmation, err := term.ReadPassword(int(os.Stdin.Fd()))
	defer wipe(confirmation)
	fmt.Println()
	if err != nil {
		return fmt.Errorf("read password confirmation: %w", err)
	}
	if string(password) != string(confirmation) {
		return errors.New("passwords do not match")
	}
	if !model.ValidAdminPassword(string(password)) {
		return errors.New("administrator password must be between 6 and 14 characters")
	}

	passwordHash, err := bcrypt.GenerateFromPassword(password, 12)
	if err != nil {
		return fmt.Errorf("hash administrator password: %w", err)
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return fmt.Errorf("generate administrator ID: %w", err)
	}
	id := base64.RawURLEncoding.EncodeToString(idBytes)
	createCtx, cancelCreate := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelCreate()
	if err := store.CreateFirstAdmin(createCtx, id, email, passwordHash); err != nil {
		return err
	}
	fmt.Println("Initial administrator account created.")
	return nil
}

func wipe(value []byte) {
	for i := range value {
		value[i] = 0
	}
}
