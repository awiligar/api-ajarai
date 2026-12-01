package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port         string
	DatabaseURL  string
	SESFrom      string
	AWSRegion    string
	FrontendURL  string
	CookieDomain string
	CookieSecure bool
}

func Load() (Config, error) {
	cookieSecure, err := strconv.ParseBool(getenv("COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid COOKIE_SECURE value: %w", err)
	}

	cfg := Config{
		Port:         getenv("PORT", "8080"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		SESFrom:      os.Getenv("SES_FROM"),
		AWSRegion:    os.Getenv("AWS_REGION"),
		FrontendURL:  os.Getenv("FRONTEND_URL"),
		CookieDomain: os.Getenv("COOKIE_DOMAIN"),
		CookieSecure: cookieSecure,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
