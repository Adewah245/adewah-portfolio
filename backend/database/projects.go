package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"adewah-portfolio/backend/model"
)

func (c *Client) ListProjects(ctx context.Context) ([]model.Project, error) {
	rows, err := c.db.QueryContext(ctx, projectSelect+` ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	projects := make([]model.Project, 0)
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return projects, nil
}

func (c *Client) GetProject(ctx context.Context, id string) (model.Project, error) {
	project, err := scanProject(c.db.QueryRowContext(ctx, projectSelect+` WHERE id = $1`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Project{}, model.ErrNotFound
		}
		return model.Project{}, fmt.Errorf("get project: %w", err)
	}
	return project, nil
}

func (c *Client) CreateProject(ctx context.Context, project model.Project) error {
	technologies, err := json.Marshal(project.Technologies)
	if err != nil {
		return fmt.Errorf("encode project technologies: %w", err)
	}
	_, err = c.db.ExecContext(ctx, `
		INSERT INTO projects (
			id, name, description, category, technologies, project_url, github_url,
			deployment_status, integration_status, tracking_enabled
		) VALUES ($1, $2, $3, $4, $5::jsonb, NULLIF($6, ''), NULLIF($7, ''), $8, 'not_connected', FALSE)
	`, project.ID, project.Title, project.Description, project.Category, string(technologies),
		project.LiveDemoURL, project.GitHubURL, project.DeploymentStatus)
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

func (c *Client) UpdateProject(ctx context.Context, project model.Project) error {
	technologies, err := json.Marshal(project.Technologies)
	if err != nil {
		return fmt.Errorf("encode project technologies: %w", err)
	}
	result, err := c.db.ExecContext(ctx, `
		UPDATE projects
		SET name = $2, description = $3, category = $4, technologies = $5::jsonb,
		    project_url = NULLIF($6, ''), github_url = NULLIF($7, ''),
		    deployment_status = $8, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, project.ID, project.Title, project.Description, project.Category, string(technologies),
		project.LiveDemoURL, project.GitHubURL, project.DeploymentStatus)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	return requireAffected(result)
}

func (c *Client) SetDeploymentStatus(ctx context.Context, id, status string) error {
	result, err := c.db.ExecContext(ctx, `
		UPDATE projects SET deployment_status = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $1
	`, id, status)
	if err != nil {
		return fmt.Errorf("update project deployment status: %w", err)
	}
	return requireAffected(result)
}

func (c *Client) SetTrackingEnabled(ctx context.Context, id string, enabled bool) error {
	result, err := c.db.ExecContext(ctx, `
		UPDATE projects
		SET tracking_enabled = $2,
		    integration_status = CASE
		        WHEN $2 = FALSE THEN 'disabled'
		        WHEN $2 = TRUE AND EXISTS (
		            SELECT 1 FROM project_credentials
		            WHERE project_id = projects.id AND revoked_at IS NULL
		        ) THEN 'configured'
		        WHEN $2 = TRUE THEN 'not_connected'
		        ELSE integration_status
		    END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, id, enabled)
	if err != nil {
		return fmt.Errorf("update project tracking state: %w", err)
	}
	return requireAffected(result)
}

const projectSelect = `
	SELECT id, name, description, category, technologies, COALESCE(github_url, ''),
	       COALESCE(project_url, ''), deployment_status, integration_status, tracking_enabled
	FROM projects
`

type rowScanner interface {
	Scan(...any) error
}

func scanProject(row rowScanner) (model.Project, error) {
	var project model.Project
	var technologies []byte
	err := row.Scan(
		&project.ID,
		&project.Title,
		&project.Description,
		&project.Category,
		&technologies,
		&project.GitHubURL,
		&project.LiveDemoURL,
		&project.DeploymentStatus,
		&project.IntegrationStatus,
		&project.TrackingEnabled,
	)
	if err != nil {
		return model.Project{}, err
	}
	if err := json.Unmarshal(technologies, &project.Technologies); err != nil {
		return model.Project{}, fmt.Errorf("decode project technologies: %w", err)
	}
	return project, nil
}

func requireAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read affected rows: %w", err)
	}
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}
