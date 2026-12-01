package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port               string
	DatabaseURL        string
	SESFrom            string
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	FrontendURL        string
	CookieDomain       string
	CookieSecure       bool
}

func Load() (Config, error) {
	cookieSecure, err := strconv.ParseBool(getenv("COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid COOKIE_SECURE value: %w", err)
	}

	cfg := Config{
		Port:               getenv("PORT", "8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		SESFrom:            os.Getenv("SES_FROM"),
		AWSRegion:          os.Getenv("AWS_REGION"),
		AWSAccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
		AWSSecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		FrontendURL:        os.Getenv("FRONTEND_URL"),
		CookieDomain:       os.Getenv("COOKIE_DOMAIN"),
		CookieSecure:       cookieSecure,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}
	if cfg.SESFrom == "" {
		return Config{}, errors.New("SES_FROM is not set")
	}
	if cfg.AWSRegion == "" {
		return Config{}, errors.New("AWS_REGION is not set")
	}
	if (cfg.AWSAccessKeyID == "") != (cfg.AWSSecretAccessKey == "") {
		return Config{}, errors.New("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must both be set")
	}
	if cfg.FrontendURL == "" {
		return Config{}, errors.New("FRONTEND_URL is not set")
	}
	frontendURL, err := url.Parse(cfg.FrontendURL)
	if err != nil || frontendURL.Host == "" || (frontendURL.Scheme != "https" && frontendURL.Scheme != "http") {
		return Config{}, errors.New("FRONTEND_URL must be an absolute HTTP or HTTPS URL")
	}
	cfg.FrontendURL = strings.TrimRight(cfg.FrontendURL, "/")

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
