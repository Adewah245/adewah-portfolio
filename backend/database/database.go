package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"adewah-portfolio/backend/model"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const connectionTimeout = 10 * time.Second

type Client struct {
	db *sql.DB
}

func Open(ctx context.Context, databaseURL string, logger *slog.Logger) (*Client, error) {
	if strings.TrimSpace(databaseURL) == "" {
		logger.Info("DATABASE_URL is not set; starting without contact storage")
		return nil, nil
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	return openDB(ctx, db, logger)
}

func openDB(ctx context.Context, db *sql.DB, logger *slog.Logger) (*Client, error) {
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	connectCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()

	if err := db.PingContext(connectCtx); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			logger.Error("close failed PostgreSQL connection", "error", closeErr)
		}
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	if err := migrate(connectCtx, db); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			logger.Error("close PostgreSQL connection after migration failure", "error", closeErr)
		}
		return nil, fmt.Errorf("initialize database schema: %w", err)
	}

	logger.Info("connected to PostgreSQL and verified schema")
	return &Client{db: db}, nil
}

func (c *Client) PingContext(ctx context.Context) error {
	return c.db.PingContext(ctx)
}

func (c *Client) SaveContact(ctx context.Context, message model.ContactMessage) error {
	_, err := c.db.ExecContext(
		ctx,
		`INSERT INTO portfolio_contact_messages (name, email, message) VALUES ($1, $2, $3)`,
		message.Name,
		message.Email,
		message.Message,
	)
	if err != nil {
		return fmt.Errorf("insert contact message: %w", err)
	}
	return nil
}

func (c *Client) Close() error {
	return c.db.Close()
}
