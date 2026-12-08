package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"adewah-portfolio/backend/model"
)

func (c *Client) CreateFirstAdmin(ctx context.Context, id, email string, passwordHash []byte) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin initial administrator setup: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('adewah-portfolio-admin-bootstrap'))`); err != nil {
		return fmt.Errorf("lock initial administrator setup: %w", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM admins`).Scan(&count); err != nil {
		return fmt.Errorf("check administrator setup state: %w", err)
	}
	if count != 0 {
		return model.ErrAdminAlreadyInitialized
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admins(id, email, password_hash) VALUES ($1, lower($2), $3)
	`, id, email, passwordHash); err != nil {
		return fmt.Errorf("create initial administrator: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit initial administrator: %w", err)
	}
	return nil
}

func (c *Client) AdminByEmail(ctx context.Context, email string) (model.AdminAccount, error) {
	var account model.AdminAccount
	err := c.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash FROM admins WHERE email = lower($1)
	`, email).Scan(&account.ID, &account.Email, &account.PasswordHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AdminAccount{}, model.ErrNotFound
		}
		return model.AdminAccount{}, fmt.Errorf("load administrator account: %w", err)
	}
	return account, nil
}

func (c *Client) CreateAdminSession(ctx context.Context, tokenHash, csrfHash []byte, adminID string, expiresAt time.Time) error {
	_, err := c.db.ExecContext(ctx, `
		INSERT INTO admin_sessions(token_hash, admin_id, csrf_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, tokenHash, adminID, csrfHash, expiresAt.UTC())
	if err != nil {
		return fmt.Errorf("create administrator session: %w", err)
	}
	return nil
}

func (c *Client) FindAdminSession(ctx context.Context, tokenHash []byte) (model.AdminSession, error) {
	var session model.AdminSession
	err := c.db.QueryRowContext(ctx, `
		SELECT admin.id, admin.email, admin.role, session.csrf_hash, session.expires_at
		FROM admin_sessions AS session
		JOIN admins AS admin ON admin.id = session.admin_id
		WHERE session.token_hash = $1 AND session.expires_at > CURRENT_TIMESTAMP
	`, tokenHash).Scan(&session.ID, &session.Email, &session.Role, &session.CSRFHash, &session.ExpiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AdminSession{}, model.ErrNotFound
		}
		return model.AdminSession{}, fmt.Errorf("find administrator session: %w", err)
	}
	return session, nil
}

func (c *Client) DeleteAdminSession(ctx context.Context, tokenHash []byte) error {
	_, err := c.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete administrator session: %w", err)
	}
	return nil
}

func (c *Client) WriteAuditLog(ctx context.Context, adminID, action, targetType, targetID string, metadata any) error {
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("encode audit metadata: %w", err)
	}
	_, err = c.db.ExecContext(ctx, `
		INSERT INTO audit_logs(admin_id, action, target_type, target_id, metadata)
		VALUES ($1, $2, $3, $4, $5::jsonb)
	`, adminID, action, targetType, targetID, encoded)
	if err != nil {
		return fmt.Errorf("write administrator audit log: %w", err)
	}
	return nil
}

func (c *Client) AuditRecent(ctx context.Context, limit int) ([]json.RawMessage, error) {
	rows, err := c.db.QueryContext(ctx, `
		SELECT json_build_object(
			'action', action, 'targetType', target_type, 'targetId', target_id,
			'createdAt', created_at
		)
		FROM audit_logs ORDER BY created_at DESC LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("read administrator audit log: %w", err)
	}
	defer rows.Close()
	entries := make([]json.RawMessage, 0)
	for rows.Next() {
		var entry []byte
		if err := rows.Scan(&entry); err != nil {
			return nil, fmt.Errorf("scan administrator audit log: %w", err)
		}
		entries = append(entries, json.RawMessage(entry))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate administrator audit log: %w", err)
	}
	return entries, nil
}
