// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
)

type Config struct {
	Token    string
	Storage  string // "mongo" or "memory"
	MongoURI string
	MongoDB  string
	Location *time.Location
	Currency string
	LogLevel slog.Level
}

// Load reads the configuration from the process environment.
func Load() (Config, error) { return load(os.Getenv) }

func load(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	c := Config{
		Token:    get("TELEGRAM_TOKEN", ""),
		Storage:  strings.ToLower(get("STORAGE", "mongo")),
		MongoURI: get("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:  get("MONGO_DB", "coingo"),
		Currency: get("CURRENCY", ""),
	}

	var errs []error
	if c.Token == "" {
		errs = append(errs, errors.New("TELEGRAM_TOKEN is required (get one from @BotFather)"))
	}
	if c.Storage != "mongo" && c.Storage != "memory" {
		errs = append(errs, fmt.Errorf("STORAGE must be \"mongo\" or \"memory\", got %q", c.Storage))
	}

	tz := get("TIMEZONE", "UTC")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		errs = append(errs, fmt.Errorf("TIMEZONE %q is not a known time zone (try Europe/Moscow)", tz))
	}
	c.Location = loc

	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	return c, errors.Join(errs...)
}
