package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
	"github.com/yandrienko/webhook-delivery-service/internal/repository"
	"github.com/yandrienko/webhook-delivery-service/pkg/backoff"
	"github.com/yandrienko/webhook-delivery-service/pkg/signing"
)

// DeliveryEngineConfig controls polling, retries and HTTP runtime settings.
type DeliveryEngineConfig struct {
	Workers              int
	QueueCapacity        int
	MaxClaimBatch        int
	PollInterval         time.Duration
	RecoveryInterval     time.Duration
	LeaseTTL             time.Duration
	RequestTimeout       time.Duration
	BaseBackoff          time.Duration
	MaxBackoff           time.Duration
	JitterFraction       float64
	ResponseExcerptBytes int64
	UserAgent            string
	HTTPMaxIdleConns     int
	HTTPMaxConnsPerHost  int
}

// DeliveryEngine runs polling, delivery attempts and retry scheduling.
type DeliveryEngine struct {
	store   repository.Store
	logger  *slog.Logger
	metrics *Metrics
	config  DeliveryEngineConfig
	client  *http.Client

	leaseOwner string
	queue      chan *domain.ClaimedDelivery

	cancel context.CancelFunc
	wg     sync.WaitGroup

	rngMu sync.Mutex
	rng   *rand.Rand
}

// NewDeliveryEngine creates a ready-to-start delivery engine.
func NewDeliveryEngine(store repository.Store, logger *slog.Logger, metrics *Metrics, config DeliveryEngineConfig) *DeliveryEngine {
	transport := &http.Transport{
		MaxIdleConns:        config.HTTPMaxIdleConns,
		MaxConnsPerHost:     config.HTTPMaxConnsPerHost,
		MaxIdleConnsPerHost: config.HTTPMaxConnsPerHost,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	}

	return &DeliveryEngine{
		store:      store,
		logger:     logger,
		metrics:    metrics,
		config:     config,
		client:     &http.Client{Transport: transport},
		leaseOwner: fmt.Sprintf("worker-%d", time.Now().UnixNano()),
		queue:      make(chan *domain.ClaimedDelivery, config.QueueCapacity),
		rng:        rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Start launches all background loops.
func (e *DeliveryEngine) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	e.cancel = cancel

	e.wg.Add(1)
	go e.runPoller(ctx)

	e.wg.Add(1)
	go e.runLeaseRecovery(ctx)

	for i := 0; i < e.config.Workers; i++ {
		e.wg.Add(1)
		go e.runWorker(ctx, i+1)
	}
}

// Stop cancels the background loops and waits for them to finish.
func (e *DeliveryEngine) Stop() {
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
}

func (e *DeliveryEngine) runPoller(ctx context.Context) {
	defer e.wg.Done()

	e.pollOnce(ctx)

	ticker := time.NewTicker(e.config.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.pollOnce(ctx)
		}
	}
}

func (e *DeliveryEngine) runLeaseRecovery(ctx context.Context) {
	defer e.wg.Done()

	e.recoverExpiredLeases(ctx)

	ticker := time.NewTicker(e.config.RecoveryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.recoverExpiredLeases(ctx)
		}
	}
}

func (e *DeliveryEngine) runWorker(ctx context.Context, workerID int) {
	defer e.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case delivery := <-e.queue:
			if delivery == nil {
				continue
			}
			e.handleDelivery(ctx, workerID, delivery)
		}
	}
}

func (e *DeliveryEngine) pollOnce(ctx context.Context) {
	available := cap(e.queue) - len(e.queue)
	if available <= 0 {
		return
	}

	limit := e.config.MaxClaimBatch
	if available < limit {
		limit = available
	}

	claimed, err := e.store.ClaimReadyDeliveries(ctx, limit, e.leaseOwner, e.config.LeaseTTL)
	if err != nil {
		e.logger.Error("failed to claim deliveries", slog.Any("error", err))
		return
	}
	if len(claimed) == 0 {
		return
	}

	e.metrics.DeliveriesClaimed.Add(float64(len(claimed)))

	for _, item := range claimed {
		select {
		case <-ctx.Done():
			return
		case e.queue <- item:
		}
	}
}

func (e *DeliveryEngine) recoverExpiredLeases(ctx context.Context) {
	recovered, err := e.store.RecoverExpiredLeases(ctx, e.config.MaxClaimBatch)
	if err != nil {
		e.logger.Error("failed to recover expired leases", slog.Any("error", err))
		return
	}
	if recovered > 0 {
		e.metrics.LeaseRecovered.Add(float64(recovered))
	}
}

func (e *DeliveryEngine) handleDelivery(ctx context.Context, workerID int, item *domain.ClaimedDelivery) {
	startedAt := time.Now().UTC()
	attemptNo := item.AttemptCount + 1

	statusCode, excerpt, err := e.sendWebhook(ctx, item)
	finishedAt := time.Now().UTC()
	duration := finishedAt.Sub(startedAt)

	result := e.classifyAttempt(item, attemptNo, statusCode, excerpt, err, startedAt, finishedAt, duration)
	e.metrics.DeliveryAttempts.WithLabelValues(result.Outcome).Inc()
	e.metrics.DeliveryDuration.Observe(duration.Seconds())

	if err := e.store.FinishDeliveryAttempt(ctx, result); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			e.logger.Warn("delivery lease lost before attempt result could be stored",
				slog.Int("worker_id", workerID),
				slog.String("delivery_id", item.DeliveryID),
				slog.Int("attempt_no", attemptNo),
			)
			return
		}

		e.logger.Error("failed to persist delivery attempt",
			slog.Int("worker_id", workerID),
			slog.String("delivery_id", item.DeliveryID),
			slog.Int("attempt_no", attemptNo),
			slog.Any("error", err),
		)
		return
	}

	attrs := []slog.Attr{
		slog.Int("worker_id", workerID),
		slog.String("delivery_id", item.DeliveryID),
		slog.String("event_id", item.EventID),
		slog.String("webhook_id", item.WebhookID),
		slog.Int("attempt_no", attemptNo),
		slog.String("outcome", result.Outcome),
		slog.String("status", string(result.FinalStatus)),
		slog.Duration("duration", duration),
	}
	if statusCode != nil {
		attrs = append(attrs, slog.Int("http_status", *statusCode))
	}
	if result.NextAttemptAt != nil {
		attrs = append(attrs, slog.Time("next_attempt_at", *result.NextAttemptAt))
	}

	e.logger.LogAttrs(ctx, slog.LevelInfo, "delivery attempt processed", attrs...)
}

func (e *DeliveryEngine) sendWebhook(parent context.Context, item *domain.ClaimedDelivery) (*int, string, error) {
	requestCtx, cancel := context.WithTimeout(parent, e.config.RequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, item.WebhookURL, bytes.NewReader(item.PayloadBody))
	if err != nil {
		return nil, "", fmt.Errorf("build request: %w", err)
	}

	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", e.config.UserAgent)
	req.Header.Set("X-Webhook-Event", item.EventType)
	req.Header.Set("X-Webhook-Delivery", item.DeliveryID)
	req.Header.Set("X-Webhook-Timestamp", timestamp)
	req.Header.Set("X-Hub-Signature-256", signing.HMACSHA256Header(item.WebhookSecret, item.PayloadBody))

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	excerpt, readErr := readResponseExcerpt(resp.Body, e.config.ResponseExcerptBytes)
	if readErr != nil {
		excerpt = excerpt + " [read error: " + readErr.Error() + "]"
	}

	statusCode := resp.StatusCode
	return &statusCode, excerpt, nil
}

func (e *DeliveryEngine) classifyAttempt(
	item *domain.ClaimedDelivery,
	attemptNo int,
	statusCode *int,
	excerpt string,
	sendErr error,
	startedAt time.Time,
	finishedAt time.Time,
	duration time.Duration,
) repository.FinishDeliveryAttemptParams {
	result := repository.FinishDeliveryAttemptParams{
		DeliveryID:      item.DeliveryID,
		AttemptNo:       attemptNo,
		ResponseExcerpt: excerpt,
		Duration:        duration,
		StartedAt:       startedAt,
		FinishedAt:      finishedAt,
		AttemptCount:    attemptNo,
		LeaseOwner:      item.LeaseOwner,
	}

	if sendErr == nil && statusCode != nil && *statusCode >= 200 && *statusCode < 300 {
		deliveredAt := finishedAt
		result.Outcome = "success"
		result.FinalStatus = domain.DeliveryStatusDelivered
		result.HTTPStatus = statusCode
		result.DeliveredAt = &deliveredAt
		return result
	}

	var errorText string
	if sendErr != nil {
		errorText = sendErr.Error()
	} else if statusCode != nil {
		errorText = fmt.Sprintf("received HTTP %d", *statusCode)
	} else {
		errorText = "delivery failed"
	}
	result.ErrorText = &errorText
	result.HTTPStatus = statusCode

	if isRetryable(sendErr, statusCode) && attemptNo < item.MaxAttempts {
		delay := e.nextBackoff(attemptNo)
		nextAttemptAt := finishedAt.Add(delay)
		result.Outcome = "retryable"
		result.FinalStatus = domain.DeliveryStatusRetryable
		result.NextAttemptAt = &nextAttemptAt
		e.metrics.RetryDelay.Observe(delay.Seconds())
		return result
	}

	result.Outcome = "dead"
	result.FinalStatus = domain.DeliveryStatusDead
	return result
}

func (e *DeliveryEngine) nextBackoff(attemptNo int) time.Duration {
	e.rngMu.Lock()
	defer e.rngMu.Unlock()

	return backoff.ExponentialJitter(attemptNo, e.config.BaseBackoff, e.config.MaxBackoff, e.config.JitterFraction, e.rng)
}

func isRetryable(err error, statusCode *int) bool {
	if err != nil {
		return true
	}
	if statusCode == nil {
		return true
	}
	if *statusCode == http.StatusRequestTimeout || *statusCode == http.StatusTooManyRequests {
		return true
	}
	return *statusCode >= 500
}

func readResponseExcerpt(reader io.Reader, maxBytes int64) (string, error) {
	if maxBytes <= 0 {
		maxBytes = 2048
	}

	limited := io.LimitReader(reader, maxBytes)
	body, err := io.ReadAll(limited)
	return string(body), err
}
