package model

type Project struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Technologies      []string `json:"technologies"`
	GitHubURL         string   `json:"githubUrl,omitempty"`
	LiveDemoURL       string   `json:"liveDemoUrl,omitempty"`
	Category          string   `json:"category"`
	DeploymentStatus  string   `json:"deploymentStatus"`
	IntegrationStatus string   `json:"integrationStatus"`
	TrackingEnabled   bool     `json:"trackingEnabled"`
}

func Projects() []Project {
	return []Project{
		{
			ID:                "my-padi",
			Title:             "My PADI",
			Description:       "An AI-powered personal companion.",
			Technologies:      []string{},
			Category:          "AI",
			DeploymentStatus:  "deployed",
			IntegrationStatus: "not_connected",
		},
		{
			ID:                "agrilinks",
			Title:             "Agrilinks",
			Description:       "An agricultural technology platform.",
			Technologies:      []string{"Go", "PostgreSQL", "React"},
			GitHubURL:         "https://github.com/Adewah245/agrilinks",
			Category:          "Full-Stack",
			DeploymentStatus:  "not_deployed",
			IntegrationStatus: "not_connected",
		},
	}
}
