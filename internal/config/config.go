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
	Port                    string
	DatabaseURL             string
	SESFrom                 string
	AWSRegion               string
	AWSAccessKeyID          string
	AWSSecretAccessKey      string
	FrontendURL             string
	FrontendDashboardURL    string
	CookieDomain            string
	CookieSecure            bool
	MidtransEnvironment     string
	MidtransSignatureSecret string
	MidtransServerKey       string
	MidtransClientKey       string
	MidtransMerchantID      string
	MidtransFinishURL       string
	MidtransUnfinishURL     string
	MidtransErrorURL        string
	MidtransNotificationURL string
	MidtransExpiryDuration  int
	MidtransExpiryUnit      string
}

func Load() (Config, error) {
	cookieSecure, err := strconv.ParseBool(getenv("COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid COOKIE_SECURE value: %w", err)
	}
	midtransExpiryDuration, err := strconv.Atoi(getenv("MIDTRANS_EXPIRY_DURATION", "24"))
	if err != nil || midtransExpiryDuration <= 0 {
		return Config{}, errors.New("MIDTRANS_EXPIRY_DURATION must be a positive integer")
	}

	cfg := Config{
		Port:                    getenv("PORT", "8080"),
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		SESFrom:                 os.Getenv("SES_FROM"),
		AWSRegion:               os.Getenv("AWS_REGION"),
		AWSAccessKeyID:          os.Getenv("AWS_ACCESS_KEY_ID"),
		AWSSecretAccessKey:      os.Getenv("AWS_SECRET_ACCESS_KEY"),
		FrontendURL:             os.Getenv("FRONTEND_URL"),
		FrontendDashboardURL:    os.Getenv("FRONTEND_DASHBOARD_URL"),
		CookieDomain:            os.Getenv("COOKIE_DOMAIN"),
		CookieSecure:            cookieSecure,
		MidtransEnvironment:     getenv("MIDTRANS_ENVIRONMENT", "sandbox"),
		MidtransSignatureSecret: os.Getenv("MIDTRANS_SIGNATURE_SECRET_KEY"),
		MidtransServerKey:       os.Getenv("MIDTRANS_SERVER_KEY"),
		MidtransClientKey:       os.Getenv("MIDTRANS_CLIENT_KEY"),
		MidtransMerchantID:      os.Getenv("MIDTRANS_MERCHANT_ID"),
		MidtransFinishURL:       os.Getenv("MIDTRANS_FINISH_URL"),
		MidtransUnfinishURL:     os.Getenv("MIDTRANS_UNFINISH_URL"),
		MidtransErrorURL:        os.Getenv("MIDTRANS_ERROR_URL"),
		MidtransNotificationURL: os.Getenv("MIDTRANS_NOTIFICATION_URL"),
		MidtransExpiryDuration:  midtransExpiryDuration,
		MidtransExpiryUnit:      getenv("MIDTRANS_EXPIRY_UNIT", "hour"),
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
	if cfg.FrontendDashboardURL == "" {
		return Config{}, errors.New("FRONTEND_DASHBOARD_URL is not set")
	}
	if cfg.MidtransEnvironment != "sandbox" && cfg.MidtransEnvironment != "production" {
		return Config{}, errors.New("MIDTRANS_ENVIRONMENT must be sandbox or production")
	}
	if cfg.MidtransExpiryUnit != "minute" && cfg.MidtransExpiryUnit != "hour" && cfg.MidtransExpiryUnit != "day" {
		return Config{}, errors.New("MIDTRANS_EXPIRY_UNIT must be minute, hour, or day")
	}
	cfg.FrontendURL, err = normalizeFrontendURL("FRONTEND_URL", cfg.FrontendURL)
	if err != nil {
		return Config{}, err
	}
	cfg.FrontendDashboardURL, err = normalizeFrontendURL("FRONTEND_DASHBOARD_URL", cfg.FrontendDashboardURL)
	if err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func normalizeFrontendURL(name, value string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", fmt.Errorf("%s must be an absolute HTTP or HTTPS URL", name)
	}
	return strings.TrimRight(value, "/"), nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
