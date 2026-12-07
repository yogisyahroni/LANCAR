// Package config — fail-closed environment validation for the pilot
// notification service. Same posture as api-gateway/envValidation.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Port           string
	Environment    string
	DatabaseURL    string
	InternalAPIKey string
}

// Port reads the listen port with a pilot default, overridable by env.
func Port() string {
	if p := strings.TrimSpace(os.Getenv("NOTIFICATION_PORT")); p != "" {
		return p
	}
	return "8110"
}

// Load validates required configuration. Fail-closed: missing required values
// are an error, never a silent default.
func Load() (Config, error) {
	cfg := Config{
		Port:           Port(),
		Environment:    strings.TrimSpace(os.Getenv("ENVIRONMENT")),
		DatabaseURL:    strings.TrimSpace(os.Getenv("DATABASE_URL")),
		InternalAPIKey: os.Getenv("INTERNAL_API_KEY"),
	}
	if cfg.Environment == "" {
		return cfg, errors.New("ENVIRONMENT is required")
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	if cfg.Environment == "production" && cfg.InternalAPIKey == "" {
		return cfg, fmt.Errorf("INTERNAL_API_KEY is required in production")
	}
	switch strings.ToLower(cfg.Environment) {
	case "development", "staging", "production", "test":
	default:
		return cfg, fmt.Errorf("ENVIRONMENT must be development|staging|production|test, got %q", cfg.Environment)
	}
	return cfg, nil
}
