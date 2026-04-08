package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/yandrienko/webhook-delivery-service/internal/api/deliveries"
	"github.com/yandrienko/webhook-delivery-service/internal/api/events"
	"github.com/yandrienko/webhook-delivery-service/internal/api/health"
	"github.com/yandrienko/webhook-delivery-service/internal/api/webhooks"
	"github.com/yandrienko/webhook-delivery-service/internal/repository"
	"github.com/yandrienko/webhook-delivery-service/internal/service"
	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

// Application manages the service lifecycle.
type Application struct {
	config *Config
	logger *slog.Logger
	server *http.Server
	pool   *pgxpool.Pool
	engine *service.DeliveryEngine
}

// New creates a fully wired application instance.
func New(config *Config) (*Application, error) {
	logger := newLogger(config.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := runMigrations(ctx, config.DatabaseURL, config.MigrationsDir); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	pool, err := pgxpool.New(ctx, config.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	store := repository.NewPostgresStore(pool)
	metrics := service.NewMetrics(
		service.MetricCountWithTimeout(store.CountReadyDeliveries),
		service.MetricCountWithTimeout(store.CountInflightDeliveries),
	)

	webhookService := service.NewWebhookService(store)
	eventService := service.NewEventService(store, config.DeliveryMaxAttempts, metrics)
	deliveryService := service.NewDeliveryService(store)

	webhookHandler := webhooks.NewHandler(logger.With("component", "api_webhooks"), webhookService, config.MaxRequestBodyBytes)
	eventHandler := events.NewHandler(logger.With("component", "api_events"), eventService, config.MaxRequestBodyBytes)
	deliveryHandler := deliveries.NewHandler(logger.With("component", "api_deliveries"), deliveryService)
	healthHandler := health.NewHandler(store.Ping)

	mux := http.NewServeMux()
	webhookHandler.RegisterRoutes(mux)
	eventHandler.RegisterRoutes(mux)
	deliveryHandler.RegisterRoutes(mux)
	healthHandler.RegisterRoutes(mux)
	mux.Handle("GET /metrics", promhttp.HandlerFor(metrics.Registry, promhttp.HandlerOpts{}))

	handler := httputil.Chain(
		mux,
		httputil.RequestID(),
		httputil.Recoverer(logger),
		httputil.Logger(logger),
	)

	engine := service.NewDeliveryEngine(store, logger.With("component", "delivery_engine"), metrics, service.DeliveryEngineConfig{
		Workers:              config.DeliveryWorkers,
		QueueCapacity:        config.DeliveryQueueCapacity,
		MaxClaimBatch:        config.DeliveryMaxClaimBatch,
		PollInterval:         config.DeliveryPollInterval,
		RecoveryInterval:     config.DeliveryRecoveryInterval,
		LeaseTTL:             config.DeliveryLeaseTTL,
		RequestTimeout:       config.DeliveryRequestTimeout,
		BaseBackoff:          config.DeliveryBaseBackoff,
		MaxBackoff:           config.DeliveryMaxBackoff,
		JitterFraction:       config.DeliveryJitterFraction,
		ResponseExcerptBytes: config.DeliveryResponseExcerptMax,
		UserAgent:            "webhooks/1.0",
		HTTPMaxIdleConns:     config.HTTPMaxIdleConns,
		HTTPMaxConnsPerHost:  config.HTTPMaxConnsPerHost,
	})

	server := &http.Server{
		Addr:              config.ListenAddress,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return &Application{
		config: config,
		logger: logger,
		server: server,
		pool:   pool,
		engine: engine,
	}, nil
}

// Run starts background workers, the HTTP server and graceful shutdown handling.
func (a *Application) Run() error {
	backgroundCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	a.engine.Start(backgroundCtx)

	serverErrors := make(chan error, 1)
	go func() {
		a.logger.Info("server starting", slog.String("address", a.config.ListenAddress))
		if err := a.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErrors <- err
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	select {
	case err := <-serverErrors:
		cancel()
		a.engine.Stop()
		a.pool.Close()
		return fmt.Errorf("http server failed: %w", err)
	case sig := <-signals:
		a.logger.Info("shutdown signal received", slog.String("signal", sig.String()))
		return a.Shutdown()
	}
}

// Shutdown gracefully tears down the HTTP server and workers.
func (a *Application) Shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), a.config.ShutdownTimeout)
	defer cancel()

	if err := a.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}

	a.engine.Stop()
	a.pool.Close()
	a.logger.Info("application stopped")
	return nil
}

func newLogger(level string) *slog.Logger {
	var parsed slog.Level
	switch level {
	case "debug":
		parsed = slog.LevelDebug
	case "warn":
		parsed = slog.LevelWarn
	case "error":
		parsed = slog.LevelError
	default:
		parsed = slog.LevelInfo
	}

	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parsed}))
}
