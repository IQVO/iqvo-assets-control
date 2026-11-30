package main

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

// config is the environment of cmd/api.
type config struct {
	DatabaseURL         string
	MigrationsURL       string
	HTTPAddr            string
	ImportInterval      time.Duration
	EcosystemRepository string
	EcosystemRef        string
	// PlatformRepository/PlatformRef hold the Helm value files the charts render with (ADR 0009).
	PlatformRepository string
	PlatformRef        string
	GitHubOrg          string
	GitHubToken        string
	GitHubAPIURL       string
	GitHubRawURL       string
	Retention          int
	PollInterval       time.Duration
}

// loadConfig reads the environment. DATABASE_URL is required: the binary never falls back to an
// in-memory store (ADR 0003).
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		DatabaseURL:         getenv("DATABASE_URL"),
		MigrationsURL:       getenv("MIGRATIONS_DATABASE_URL"),
		HTTPAddr:            orDefault(getenv("HTTP_ADDR"), ":8080"),
		EcosystemRepository: orDefault(getenv("ECOSYSTEM_REPOSITORY"), "IQVO/ecosystem"),
		EcosystemRef:        orDefault(getenv("ECOSYSTEM_REF"), "develop"),
		PlatformRepository:  getenv("PLATFORM_REPOSITORY"),
		PlatformRef:         getenv("PLATFORM_REF"),
		GitHubOrg:           orDefault(getenv("GITHUB_ORG"), "IQVO"),
		GitHubToken:         getenv("GITHUB_TOKEN"),
		GitHubAPIURL:        getenv("GITHUB_API_URL"),
		GitHubRawURL:        getenv("GITHUB_RAW_URL"),
		ImportInterval:      time.Hour,
		Retention:           50,
		PollInterval:        5 * time.Second,
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required: iqvo-assets-control runs on PostgreSQL only")
	}
	if c.MigrationsURL == "" {
		c.MigrationsURL = c.DatabaseURL
	}
	if v := getenv("IMPORT_INTERVAL"); v != "" {
		d, err := parseDuration(v)
		if err != nil || d < 0 {
			return c, fmt.Errorf("IMPORT_INTERVAL %q is not a duration >= 0 (e.g. 1h, 30m, 0)", v)
		}
		c.ImportInterval = d
	}
	if v := getenv("SNAPSHOT_RETENTION"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return c, fmt.Errorf("SNAPSHOT_RETENTION %q is not an integer >= 1", v)
		}
		c.Retention = n
	}
	if v := getenv("IMPORT_POLL_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return c, fmt.Errorf("IMPORT_POLL_INTERVAL %q is not a positive duration", v)
		}
		c.PollInterval = d
	}
	return c, nil
}

func parseDuration(v string) (time.Duration, error) {
	if v == "0" {
		return 0, nil
	}
	return time.ParseDuration(v)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
