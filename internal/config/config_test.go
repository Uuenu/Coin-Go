package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := load(env(map[string]string{"TELEGRAM_TOKEN": "t"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Storage != "mongo" || c.MongoDB != "coingo" || c.Location.String() != "UTC" || c.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestOverrides(t *testing.T) {
	c, err := load(env(map[string]string{
		"TELEGRAM_TOKEN": "t", "STORAGE": "Memory", "TIMEZONE": "Europe/Moscow",
		"CURRENCY": "₽", "LOG_LEVEL": "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Storage != "memory" || c.Location.String() != "Europe/Moscow" || c.Currency != "₽" || c.LogLevel != slog.LevelDebug {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestErrorsAreReportedTogether(t *testing.T) {
	_, err := load(env(map[string]string{"STORAGE": "redis", "TIMEZONE": "Mars/Base"}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"TELEGRAM_TOKEN", "STORAGE", "TIMEZONE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %s: %v", want, err)
		}
	}
}
