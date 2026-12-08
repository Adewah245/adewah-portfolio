package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParsePort(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "default", want: defaultPort},
		{name: "valid", value: "9090", want: "9090"},
		{name: "non-numeric", value: "abc", wantErr: true},
		{name: "zero", value: "0", wantErr: true},
		{name: "out of range", value: "65536", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parsePort(test.value)
			if (err != nil) != test.wantErr {
				t.Fatalf("parsePort(%q) error = %v, wantErr %t", test.value, err, test.wantErr)
			}
			if err == nil && got != test.want {
				t.Fatalf("parsePort(%q) = %q, want %q", test.value, got, test.want)
			}
		})
	}
}

func TestParseOrigins(t *testing.T) {
	origins, err := parseOrigins("https://portfolio.example, http://localhost:5500,https://portfolio.example/")
	if err != nil {
		t.Fatalf("parseOrigins returned an error: %v", err)
	}
	if len(origins) != 2 || origins[0] != "https://portfolio.example" || origins[1] != "http://localhost:5500" {
		t.Fatalf("parseOrigins returned %#v", origins)
	}
}

func TestParseOriginsRejectsNonOriginURLs(t *testing.T) {
	for _, value := range []string{
		"file:///",
		"https://portfolio.example/path",
		"https://user:password@portfolio.example",
		"https://portfolio.example?query=1",
	} {
		if _, err := parseOrigins(value); err == nil {
			t.Errorf("parseOrigins(%q) accepted a non-origin URL", value)
		}
	}
}

func TestLoadDotEnvDoesNotOverrideProcessEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte(
		"TEST_DOTENV_DATABASE_URL=postgres://local.example/db\n"+
			"PORT=9090\n"+
			"# comment\n"+
			"export TEST_DOTENV_COOKIE_SECURE=true\n",
	), 0600); err != nil {
		t.Fatalf("write test .env: %v", err)
	}

	t.Setenv("PORT", "8081")
	if err := loadDotEnv(path); err != nil {
		t.Fatalf("loadDotEnv returned an error: %v", err)
	}
	if got := os.Getenv("PORT"); got != "8081" {
		t.Fatalf("process PORT = %q, want 8081", got)
	}
	if got := os.Getenv("TEST_DOTENV_DATABASE_URL"); got != "postgres://local.example/db" {
		t.Fatalf("TEST_DOTENV_DATABASE_URL = %q", got)
	}
	if got := os.Getenv("TEST_DOTENV_COOKIE_SECURE"); got != "true" {
		t.Fatalf("TEST_DOTENV_COOKIE_SECURE = %q", got)
	}
}
