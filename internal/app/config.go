package app

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds the full application runtime configuration.
type Config struct {
	ListenAddress              string
	DatabaseURL                string
	MigrationsDir              string
	LogLevel                   string
	ShutdownTimeout            time.Duration
	MaxRequestBodyBytes        int64
	DeliveryWorkers            int
	DeliveryQueueCapacity      int
	DeliveryMaxClaimBatch      int
	DeliveryPollInterval       time.Duration
	DeliveryRecoveryInterval   time.Duration
	DeliveryLeaseTTL           time.Duration
	DeliveryRequestTimeout     time.Duration
	DeliveryBaseBackoff        time.Duration
	DeliveryMaxBackoff         time.Duration
	DeliveryJitterFraction     float64
	DeliveryMaxAttempts        int
	DeliveryResponseExcerptMax int64
	HTTPMaxIdleConns           int
	HTTPMaxConnsPerHost        int
}

// LoadConfigFromEnv builds Config from environment variables and defaults.
func LoadConfigFromEnv() (*Config, error) {
	var err error
	cfg := &Config{
		ListenAddress:              getEnv("LISTEN_ADDRESS", ":8080"),
		DatabaseURL:                getEnv("DATABASE_URL", "postgres://webhooks:webhooks@localhost:5432/webhooks?sslmode=disable"),
		MigrationsDir:              getEnv("MIGRATIONS_DIR", "db/migrations"),
		LogLevel:                   getEnv("LOG_LEVEL", "info"),
		ShutdownTimeout:            mustDuration("SHUTDOWN_TIMEOUT", "30s", &err),
		MaxRequestBodyBytes:        mustInt64("MAX_REQUEST_BODY_BYTES", 1<<20, &err),
		DeliveryWorkers:            mustInt("DELIVERY_WORKERS", 64, &err),
		DeliveryQueueCapacity:      mustInt("DELIVERY_QUEUE_CAPACITY", 4096, &err),
		DeliveryMaxClaimBatch:      mustInt("DELIVERY_MAX_CLAIM_BATCH", 256, &err),
		DeliveryPollInterval:       mustDuration("DELIVERY_POLL_INTERVAL", "200ms", &err),
		DeliveryRecoveryInterval:   mustDuration("DELIVERY_RECOVERY_INTERVAL", "5s", &err),
		DeliveryLeaseTTL:           mustDuration("DELIVERY_LEASE_TTL", "30s", &err),
		DeliveryRequestTimeout:     mustDuration("DELIVERY_REQUEST_TIMEOUT", "5s", &err),
		DeliveryBaseBackoff:        mustDuration("DELIVERY_BASE_BACKOFF", "1s", &err),
		DeliveryMaxBackoff:         mustDuration("DELIVERY_MAX_BACKOFF", "5m", &err),
		DeliveryJitterFraction:     mustFloat("DELIVERY_JITTER_FRACTION", 0.2, &err),
		DeliveryMaxAttempts:        mustInt("DELIVERY_MAX_ATTEMPTS", 8, &err),
		DeliveryResponseExcerptMax: mustInt64("DELIVERY_RESPONSE_EXCERPT_BYTES", 2048, &err),
		HTTPMaxIdleConns:           mustInt("HTTP_MAX_IDLE_CONNS", 1024, &err),
		HTTPMaxConnsPerHost:        mustInt("HTTP_MAX_CONNS_PER_HOST", 512, &err),
	}
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func mustDuration(key, defaultValue string, targetErr *error) time.Duration {
	if *targetErr != nil {
		return 0
	}
	value := getEnv(key, defaultValue)
	parsed, err := time.ParseDuration(value)
	if err != nil {
		*targetErr = fmt.Errorf("%s: %w", key, err)
		return 0
	}
	return parsed
}

func mustInt(key string, defaultValue int, targetErr *error) int {
	if *targetErr != nil {
		return 0
	}
	value := getEnv(key, strconv.Itoa(defaultValue))
	parsed, err := strconv.Atoi(value)
	if err != nil {
		*targetErr = fmt.Errorf("%s: %w", key, err)
		return 0
	}
	return parsed
}

func mustInt64(key string, defaultValue int64, targetErr *error) int64 {
	if *targetErr != nil {
		return 0
	}
	value := getEnv(key, strconv.FormatInt(defaultValue, 10))
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		*targetErr = fmt.Errorf("%s: %w", key, err)
		return 0
	}
	return parsed
}

func mustFloat(key string, defaultValue float64, targetErr *error) float64 {
	if *targetErr != nil {
		return 0
	}
	value := getEnv(key, strconv.FormatFloat(defaultValue, 'f', -1, 64))
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		*targetErr = fmt.Errorf("%s: %w", key, err)
		return 0
	}
	return parsed
}
