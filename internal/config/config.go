package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	Listen      string
	DataDir     string
	DatabaseURL string
	LogLevel    slog.Level
	DevUser     string
}

func FromEnv() (Config, error) {
	c := Config{
		Listen:      env("KOSHPAL_LISTEN", ":8080"),
		DataDir:     env("KOSHPAL_DATA_DIR", "./data"),
		DatabaseURL: os.Getenv("KOSHPAL_DATABASE_URL"),
		DevUser:     env("KOSHPAL_DEV_USER", "dev"),
	}
	if err := c.LogLevel.UnmarshalText([]byte(env("KOSHPAL_LOG_LEVEL", "info"))); err != nil {
		return c, fmt.Errorf("KOSHPAL_LOG_LEVEL: %w", err)
	}
	return c, nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
