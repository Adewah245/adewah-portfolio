package database

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"

	"adewah-portfolio/backend/model"
)

func (c *Client) RotateProjectCredential(ctx context.Context, projectID, keyID string, secretHash []byte) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin project credential rotation: %w", err)
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT TRUE FROM projects WHERE id = $1 FOR UPDATE`, projectID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		return fmt.Errorf("find project for credential rotation: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE project_credentials SET revoked_at = CURRENT_TIMESTAMP
		WHERE project_id = $1 AND revoked_at IS NULL
	`, projectID); err != nil {
		return fmt.Errorf("revoke previous project credentials: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_credentials(key_id, project_id, secret_hash) VALUES ($1, $2, $3)
	`, keyID, projectID, secretHash); err != nil {
		return fmt.Errorf("store project credential: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE projects
		SET integration_status = CASE WHEN tracking_enabled THEN 'configured' ELSE 'disabled' END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, projectID); err != nil {
		return fmt.Errorf("mark project credential configured: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit project credential rotation: %w", err)
	}
	return nil
}

func (c *Client) AuthenticateProjectCredential(ctx context.Context, keyID string, providedHash []byte) (string, error) {
	var projectID string
	var storedHash []byte
	var enabled bool
	var revokedAt sql.NullTime
	err := c.db.QueryRowContext(ctx, `
		SELECT credential.project_id, credential.secret_hash, credential.revoked_at, project.tracking_enabled
		FROM project_credentials AS credential
		JOIN projects AS project ON project.id = credential.project_id
		WHERE credential.key_id = $1
	`, keyID).Scan(&projectID, &storedHash, &revokedAt, &enabled)
	if err != nil || revokedAt.Valid || !enabled ||
		len(storedHash) != len(providedHash) ||
		subtle.ConstantTimeCompare(storedHash, providedHash) != 1 {
		return "", model.ErrInvalidProjectCredential
	}
	if _, err := c.db.ExecContext(ctx, `
		UPDATE project_credentials SET last_used_at = CURRENT_TIMESTAMP WHERE key_id = $1
	`, keyID); err != nil {
		return "", fmt.Errorf("record project credential use: %w", err)
	}
	if _, err := c.db.ExecContext(ctx, `
		UPDATE projects SET integration_status = 'active', updated_at = CURRENT_TIMESTAMP WHERE id = $1
	`, projectID); err != nil {
		return "", fmt.Errorf("record project integration health: %w", err)
	}
	return projectID, nil
}
