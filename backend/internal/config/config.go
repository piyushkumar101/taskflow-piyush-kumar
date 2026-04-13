package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Auth     AuthConfig
}

type ServerConfig struct {
	Port            string
	LogLevel        string
	ShutdownTimeout time.Duration
}

type DatabaseConfig struct {
	URL            string
	MaxConnections int32
}

type AuthConfig struct {
	JWTSecret string
	JWTIssuer string
	JWTTTL    time.Duration
	AutoSeed  bool
}

func Load() (Config, error) {
	shutdownTimeout, err := time.ParseDuration(getEnv("APP_SHUTDOWN_TIMEOUT", "10s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse APP_SHUTDOWN_TIMEOUT: %w", err)
	}

	maxConnections, err := parseInt32(getEnv("APP_DATABASE_MAX_CONNECTIONS", "10"))
	if err != nil {
		return Config{}, fmt.Errorf("parse APP_DATABASE_MAX_CONNECTIONS: %w", err)
	}

	autoSeed, err := strconv.ParseBool(getEnv("APP_AUTO_SEED", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("parse APP_AUTO_SEED: %w", err)
	}

	cfg := Config{
		Server: ServerConfig{
			Port:            getEnv("APP_PORT", "8080"),
			LogLevel:        getEnv("APP_LOG_LEVEL", "info"),
			ShutdownTimeout: shutdownTimeout,
		},
		Database: DatabaseConfig{
			URL:            databaseURL(),
			MaxConnections: maxConnections,
		},
		Auth: AuthConfig{
			JWTSecret: getEnv("APP_JWT_SECRET", ""),
			JWTIssuer: getEnv("APP_JWT_ISSUER", "taskflow-api"),
			JWTTTL:    24 * time.Hour,
			AutoSeed:  autoSeed,
		},
	}

	if cfg.Auth.JWTSecret == "" {
		return Config{}, fmt.Errorf("APP_JWT_SECRET is required")
	}

	return cfg, nil
}

func databaseURL() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}

	host := getEnv("POSTGRES_HOST", "localhost")
	port := getEnv("POSTGRES_PORT", "5432")
	user := getEnv("POSTGRES_USER", "postgres")
	password := getEnv("POSTGRES_PASSWORD", "postgres")
	name := getEnv("POSTGRES_DB", "taskflow")
	sslMode := getEnv("POSTGRES_SSLMODE", "disable")

	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s", user, password, host, port, name, sslMode)
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func parseInt32(value string) (int32, error) {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	return int32(parsed), nil
}
