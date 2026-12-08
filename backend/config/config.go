package config

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultPort = "8080"

var localOrigins = []string{
	"http://localhost",
	"http://127.0.0.1",
}

type Config struct {
	Port             string
	DatabaseURL      string
	AnalyticsHashKey string
	AllowedOrigins   []string
	FrontendDir      string
	CookieSecure     bool
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	port, err := parsePort(os.Getenv("PORT"))
	if err != nil {
		return Config{}, err
	}

	originConfig := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS"))
	var origins []string
	if originConfig == "" {
		origins = defaultOrigins(port)
	} else {
		origins, err = parseOrigins(originConfig)
	}
	if err != nil {
		return Config{}, err
	}

	frontendDir := strings.TrimSpace(os.Getenv("FRONTEND_DIR"))
	if frontendDir == "" {
		frontendDir = "."
	}
	frontendDir, err = filepath.Abs(frontendDir)
	if err != nil {
		return Config{}, fmt.Errorf("resolve FRONTEND_DIR: %w", err)
	}
	cookieSecure, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("COOKIE_SECURE")))
	if os.Getenv("COOKIE_SECURE") == "" {
		cookieSecure = false
		err = nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("invalid COOKIE_SECURE: expected true or false")
	}

	analyticsHashKey := os.Getenv("ANALYTICS_HASH_KEY")
	if analyticsHashKey != "" && len(analyticsHashKey) < 32 {
		return Config{}, fmt.Errorf("ANALYTICS_HASH_KEY must contain at least 32 characters")
	}

	return Config{
		Port:             port,
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AnalyticsHashKey: analyticsHashKey,
		AllowedOrigins:   origins,
		FrontendDir:      frontendDir,
		CookieSecure:     cookieSecure,
	}, nil
}

func defaultOrigins(port string) []string {
	origins := make([]string, 0, len(localOrigins)*2)
	for _, host := range localOrigins {
		origins = append(origins, host+":"+port)
	}
	for _, host := range localOrigins {
		origins = append(origins, host+":5500")
	}
	return origins
}

func parsePort(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return defaultPort, nil
	}

	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid PORT %q: expected a number from 1 to 65535", value)
	}
	return strconv.Itoa(port), nil
}

func parseOrigins(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}

	origins := make([]string, 0)
	seen := make(map[string]struct{})
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		parsed, err := url.Parse(entry)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" ||
			parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
			return nil, fmt.Errorf("invalid ALLOWED_ORIGINS entry %q: expected an HTTP origin", entry)
		}

		origin := strings.ToLower(parsed.Scheme + "://" + parsed.Host)
		if _, exists := seen[origin]; exists {
			continue
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	return origins, nil
}

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 &&
			((value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("set .env variable %q on line %d: %w", key, lineNumber, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}
