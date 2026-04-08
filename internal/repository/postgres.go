package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
)

// PostgresStore persists all service state in PostgreSQL.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore returns a PostgreSQL-backed Store.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// Ping checks database liveness.
func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// CreateWebhook stores a webhook and its subscriptions atomically.
func (s *PostgresStore) CreateWebhook(ctx context.Context, params CreateWebhookParams) (*domain.Webhook, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var webhook domain.Webhook
	err = tx.QueryRow(ctx, `
		INSERT INTO webhooks (id, url, secret, enabled)
		VALUES ($1, $2, $3, $4)
		RETURNING id, url, secret, enabled, created_at, updated_at
	`, params.ID, params.URL, params.Secret, params.Enabled).Scan(
		&webhook.ID,
		&webhook.URL,
		&webhook.Secret,
		&webhook.Enabled,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert webhook: %w", err)
	}

	batch := &pgx.Batch{}
	for _, eventType := range params.EventTypes {
		batch.Queue(`
			INSERT INTO webhook_subscriptions (webhook_id, event_type)
			VALUES ($1, $2)
		`, params.ID, eventType)
	}

	results := tx.SendBatch(ctx, batch)
	for range params.EventTypes {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return nil, fmt.Errorf("insert subscription: %w", err)
		}
	}
	if err := results.Close(); err != nil {
		return nil, fmt.Errorf("close subscription batch: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit webhook tx: %w", err)
	}

	webhook.EventTypes = append([]string(nil), params.EventTypes...)
	return &webhook, nil
}

// ListWebhooks returns all webhooks ordered by creation time.
func (s *PostgresStore) ListWebhooks(ctx context.Context) ([]*domain.Webhook, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			w.id,
			w.url,
			w.secret,
			w.enabled,
			COALESCE(array_remove(array_agg(ws.event_type ORDER BY ws.event_type), NULL), '{}') AS event_types,
			w.created_at,
			w.updated_at
		FROM webhooks w
		LEFT JOIN webhook_subscriptions ws ON ws.webhook_id = w.id
		GROUP BY w.id
		ORDER BY w.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list webhooks: %w", err)
	}
	defer rows.Close()

	webhooks := make([]*domain.Webhook, 0)
	for rows.Next() {
		webhook, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		webhooks = append(webhooks, webhook)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate webhooks: %w", err)
	}

	return webhooks, nil
}

// GetWebhook returns one webhook by ID.
func (s *PostgresStore) GetWebhook(ctx context.Context, id string) (*domain.Webhook, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT
			w.id,
			w.url,
			w.secret,
			w.enabled,
			COALESCE(array_remove(array_agg(ws.event_type ORDER BY ws.event_type), NULL), '{}') AS event_types,
			w.created_at,
			w.updated_at
		FROM webhooks w
		LEFT JOIN webhook_subscriptions ws ON ws.webhook_id = w.id
		WHERE w.id = $1
		GROUP BY w.id
	`, id)

	webhook, err := scanWebhook(row)
	if err != nil {
		return nil, err
	}

	return webhook, nil
}

// IngestEvent persists the event and fans it out to matching webhooks in one transaction.
func (s *PostgresStore) IngestEvent(ctx context.Context, params IngestEventParams) (*domain.IngestResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	insertedEvent, created, err := s.insertOrLoadEvent(ctx, tx, params)
	if err != nil {
		return nil, err
	}

	if !created {
		fanoutSize, err := s.countEventDeliveries(ctx, tx, insertedEvent.ID)
		if err != nil {
			return nil, err
		}

		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit duplicate event tx: %w", err)
		}

		return &domain.IngestResult{
			Event:      insertedEvent,
			Created:    false,
			FanoutSize: fanoutSize,
		}, nil
	}

	webhookIDs, err := s.selectWebhookIDsForEventType(ctx, tx, params.EventType)
	if err != nil {
		return nil, err
	}

	insertedDeliveries, err := s.insertDeliveries(ctx, tx, insertedEvent.ID, webhookIDs, params.MaxAttempts)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit ingest tx: %w", err)
	}

	return &domain.IngestResult{
		Event:      insertedEvent,
		Created:    true,
		FanoutSize: insertedDeliveries,
	}, nil
}

// GetEvent returns one event by ID.
func (s *PostgresStore) GetEvent(ctx context.Context, id string) (*domain.Event, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, source, source_event_id, event_type, payload_body, created_at
		FROM events
		WHERE id = $1
	`, id)

	event, err := scanEvent(row)
	if err != nil {
		return nil, err
	}

	return event, nil
}

// ListDeliveriesByEvent returns delivery summaries for an event.
func (s *PostgresStore) ListDeliveriesByEvent(ctx context.Context, eventID string) ([]*domain.Delivery, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			id,
			event_id,
			webhook_id,
			status,
			attempt_count,
			max_attempts,
			next_attempt_at,
			lease_owner,
			lease_expires_at,
			last_http_status,
			last_error,
			delivered_at,
			created_at,
			updated_at
		FROM deliveries
		WHERE event_id = $1
		ORDER BY created_at ASC
	`, eventID)
	if err != nil {
		return nil, fmt.Errorf("list deliveries by event: %w", err)
	}
	defer rows.Close()

	deliveries := make([]*domain.Delivery, 0)
	for rows.Next() {
		delivery, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		deliveries = append(deliveries, delivery)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deliveries: %w", err)
	}

	return deliveries, nil
}

// GetDelivery returns one delivery with event, webhook and attempt history.
func (s *PostgresStore) GetDelivery(ctx context.Context, id string) (*domain.DeliveryDetails, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT
			d.id,
			d.event_id,
			d.webhook_id,
			d.status,
			d.attempt_count,
			d.max_attempts,
			d.next_attempt_at,
			d.lease_owner,
			d.lease_expires_at,
			d.last_http_status,
			d.last_error,
			d.delivered_at,
			d.created_at,
			d.updated_at,
			e.id,
			e.source,
			e.source_event_id,
			e.event_type,
			e.payload_body,
			e.created_at,
			w.id,
			w.url,
			w.secret,
			w.enabled,
			COALESCE(array_remove(array_agg(ws.event_type ORDER BY ws.event_type), NULL), '{}') AS event_types,
			w.created_at,
			w.updated_at
		FROM deliveries d
		JOIN events e ON e.id = d.event_id
		JOIN webhooks w ON w.id = d.webhook_id
		LEFT JOIN webhook_subscriptions ws ON ws.webhook_id = w.id
		WHERE d.id = $1
		GROUP BY d.id, e.id, w.id
	`, id)

	delivery, err := scanDeliveryWithRelations(row)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT
			id,
			delivery_id,
			attempt_no,
			outcome,
			http_status,
			error_text,
			duration_ms,
			response_excerpt,
			started_at,
			finished_at
		FROM delivery_attempts
		WHERE delivery_id = $1
		ORDER BY attempt_no ASC
	`, id)
	if err != nil {
		return nil, fmt.Errorf("query delivery attempts: %w", err)
	}
	defer rows.Close()

	attempts := make([]*domain.DeliveryAttempt, 0)
	for rows.Next() {
		attempt, err := scanDeliveryAttempt(rows)
		if err != nil {
			return nil, err
		}
		attempts = append(attempts, attempt)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery attempts: %w", err)
	}

	delivery.Attempts = attempts
	return delivery, nil
}

// ClaimReadyDeliveries claims ready deliveries using lease-based concurrency control.
func (s *PostgresStore) ClaimReadyDeliveries(ctx context.Context, limit int, leaseOwner string, leaseTTL time.Duration) ([]*domain.ClaimedDelivery, error) {
	if limit <= 0 {
		return nil, nil
	}

	leaseExpiresAt := time.Now().UTC().Add(leaseTTL)

	rows, err := s.pool.Query(ctx, `
		WITH claimed AS (
			SELECT d.id
			FROM deliveries d
			WHERE d.status IN ('pending', 'retryable')
				AND (d.next_attempt_at IS NULL OR d.next_attempt_at <= NOW())
				AND (d.lease_expires_at IS NULL OR d.lease_expires_at <= NOW())
			ORDER BY d.next_attempt_at ASC NULLS FIRST, d.created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		),
		updated AS (
			UPDATE deliveries d
			SET
				status = 'processing',
				lease_owner = $2,
				lease_expires_at = $3,
				updated_at = NOW()
			FROM claimed
			WHERE d.id = claimed.id
			RETURNING d.id, d.event_id, d.webhook_id, d.attempt_count, d.max_attempts, d.lease_owner, d.lease_expires_at
		)
		SELECT
			u.id,
			u.event_id,
			u.webhook_id,
			w.url,
			w.secret,
			e.event_type,
			e.payload_body,
			u.attempt_count,
			u.max_attempts,
			u.lease_owner,
			u.lease_expires_at
		FROM updated u
		JOIN events e ON e.id = u.event_id
		JOIN webhooks w ON w.id = u.webhook_id
		ORDER BY u.id
	`, limit, leaseOwner, leaseExpiresAt)
	if err != nil {
		return nil, fmt.Errorf("claim ready deliveries: %w", err)
	}
	defer rows.Close()

	claimed := make([]*domain.ClaimedDelivery, 0)
	for rows.Next() {
		item := &domain.ClaimedDelivery{}
		if err := rows.Scan(
			&item.DeliveryID,
			&item.EventID,
			&item.WebhookID,
			&item.WebhookURL,
			&item.WebhookSecret,
			&item.EventType,
			&item.PayloadBody,
			&item.AttemptCount,
			&item.MaxAttempts,
			&item.LeaseOwner,
			&item.LeaseExpiresAt,
		); err != nil {
			return nil, fmt.Errorf("scan claimed delivery: %w", err)
		}
		claimed = append(claimed, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claimed deliveries: %w", err)
	}

	return claimed, nil
}

// FinishDeliveryAttempt writes attempt history and updates delivery state atomically.
func (s *PostgresStore) FinishDeliveryAttempt(ctx context.Context, params FinishDeliveryAttemptParams) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin finish tx: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO delivery_attempts (
			id,
			delivery_id,
			attempt_no,
			outcome,
			http_status,
			error_text,
			duration_ms,
			response_excerpt,
			started_at,
			finished_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, uuid.NewString(), params.DeliveryID, params.AttemptNo, params.Outcome, params.HTTPStatus, params.ErrorText, params.Duration.Milliseconds(), params.ResponseExcerpt, params.StartedAt, params.FinishedAt)
	if err != nil {
		return fmt.Errorf("insert delivery attempt: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE deliveries
		SET
			status = $2,
			attempt_count = $3,
			next_attempt_at = $4,
			lease_owner = NULL,
			lease_expires_at = NULL,
			last_http_status = $5,
			last_error = $6,
			delivered_at = $7,
			updated_at = NOW()
		WHERE id = $1
			AND status = 'processing'
			AND lease_owner = $8
	`, params.DeliveryID, params.FinalStatus, params.AttemptCount, params.NextAttemptAt, params.HTTPStatus, params.ErrorText, params.DeliveredAt, params.LeaseOwner)
	if err != nil {
		return fmt.Errorf("update delivery after attempt: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit finish tx: %w", err)
	}

	return nil
}

// RecoverExpiredLeases returns expired processing jobs back into the retryable queue.
func (s *PostgresStore) RecoverExpiredLeases(ctx context.Context, limit int) (int64, error) {
	if limit <= 0 {
		limit = 1000
	}

	tag, err := s.pool.Exec(ctx, `
		WITH expired AS (
			SELECT id
			FROM deliveries
			WHERE status = 'processing'
				AND lease_expires_at <= NOW()
			ORDER BY lease_expires_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE deliveries d
		SET
			status = 'retryable',
			lease_owner = NULL,
			lease_expires_at = NULL,
			next_attempt_at = NOW(),
			last_error = COALESCE(last_error, 'lease expired before completion'),
			updated_at = NOW()
		FROM expired
		WHERE d.id = expired.id
	`, limit)
	if err != nil {
		return 0, fmt.Errorf("recover expired leases: %w", err)
	}

	return tag.RowsAffected(), nil
}

// CountReadyDeliveries counts all deliveries that are ready to be processed now.
func (s *PostgresStore) CountReadyDeliveries(ctx context.Context) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE status IN ('pending', 'retryable')
			AND (next_attempt_at IS NULL OR next_attempt_at <= NOW())
	`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count ready deliveries: %w", err)
	}
	return count, nil
}

// CountInflightDeliveries counts currently leased processing deliveries.
func (s *PostgresStore) CountInflightDeliveries(ctx context.Context) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE status = 'processing'
			AND lease_expires_at > NOW()
	`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count inflight deliveries: %w", err)
	}
	return count, nil
}

func (s *PostgresStore) insertOrLoadEvent(ctx context.Context, tx pgx.Tx, params IngestEventParams) (*domain.Event, bool, error) {
	row := tx.QueryRow(ctx, `
		INSERT INTO events (id, source, source_event_id, event_type, payload_json, payload_body)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		ON CONFLICT (source, source_event_id) DO NOTHING
		RETURNING id, source, source_event_id, event_type, payload_body, created_at
	`, params.ID, params.Source, params.SourceEventID, params.EventType, string(params.PayloadBody), params.PayloadBody)

	event, err := scanEvent(row)
	if err == nil {
		return event, true, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}

	row = tx.QueryRow(ctx, `
		SELECT id, source, source_event_id, event_type, payload_body, created_at
		FROM events
		WHERE source = $1 AND source_event_id = $2
	`, params.Source, params.SourceEventID)

	event, err = scanEvent(row)
	if err != nil {
		return nil, false, err
	}
	return event, false, nil
}

func (s *PostgresStore) countEventDeliveries(ctx context.Context, tx pgx.Tx, eventID string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE event_id = $1
	`, eventID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count event deliveries: %w", err)
	}
	return count, nil
}

func (s *PostgresStore) selectWebhookIDsForEventType(ctx context.Context, tx pgx.Tx, eventType string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT w.id
		FROM webhooks w
		JOIN webhook_subscriptions ws ON ws.webhook_id = w.id
		WHERE w.enabled = TRUE
			AND ws.event_type = $1
		ORDER BY w.created_at ASC
	`, eventType)
	if err != nil {
		return nil, fmt.Errorf("select webhook ids: %w", err)
	}
	defer rows.Close()

	webhookIDs := make([]string, 0)
	for rows.Next() {
		var webhookID string
		if err := rows.Scan(&webhookID); err != nil {
			return nil, fmt.Errorf("scan webhook id: %w", err)
		}
		webhookIDs = append(webhookIDs, webhookID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate webhook ids: %w", err)
	}

	return webhookIDs, nil
}

func (s *PostgresStore) insertDeliveries(ctx context.Context, tx pgx.Tx, eventID string, webhookIDs []string, maxAttempts int) (int, error) {
	if len(webhookIDs) == 0 {
		return 0, nil
	}

	batch := &pgx.Batch{}
	for _, webhookID := range webhookIDs {
		batch.Queue(`
			INSERT INTO deliveries (
				id,
				event_id,
				webhook_id,
				status,
				attempt_count,
				max_attempts,
				next_attempt_at
			)
			VALUES ($1, $2, $3, 'pending', 0, $4, NOW())
			ON CONFLICT (event_id, webhook_id) DO NOTHING
		`, uuid.NewString(), eventID, webhookID, maxAttempts)
	}

	results := tx.SendBatch(ctx, batch)
	inserted := 0
	for range webhookIDs {
		tag, err := results.Exec()
		if err != nil {
			_ = results.Close()
			return 0, fmt.Errorf("insert delivery: %w", err)
		}
		inserted += int(tag.RowsAffected())
	}

	if err := results.Close(); err != nil {
		return 0, fmt.Errorf("close delivery batch: %w", err)
	}

	return inserted, nil
}

func scanWebhook(scanner interface {
	Scan(dest ...any) error
}) (*domain.Webhook, error) {
	var eventTypes []string
	webhook := &domain.Webhook{}

	err := scanner.Scan(
		&webhook.ID,
		&webhook.URL,
		&webhook.Secret,
		&webhook.Enabled,
		&eventTypes,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan webhook: %w", err)
	}

	webhook.EventTypes = eventTypes
	return webhook, nil
}

func scanEvent(scanner interface {
	Scan(dest ...any) error
}) (*domain.Event, error) {
	event := &domain.Event{}
	err := scanner.Scan(
		&event.ID,
		&event.Source,
		&event.SourceEventID,
		&event.EventType,
		&event.PayloadBody,
		&event.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan event: %w", err)
	}
	return event, nil
}

func scanDelivery(scanner interface {
	Scan(dest ...any) error
}) (*domain.Delivery, error) {
	var nextAttemptAt sql.NullTime
	var leaseOwner sql.NullString
	var leaseExpiresAt sql.NullTime
	var lastHTTPStatus sql.NullInt32
	var lastError sql.NullString
	var deliveredAt sql.NullTime

	delivery := &domain.Delivery{}
	err := scanner.Scan(
		&delivery.ID,
		&delivery.EventID,
		&delivery.WebhookID,
		&delivery.Status,
		&delivery.AttemptCount,
		&delivery.MaxAttempts,
		&nextAttemptAt,
		&leaseOwner,
		&leaseExpiresAt,
		&lastHTTPStatus,
		&lastError,
		&deliveredAt,
		&delivery.CreatedAt,
		&delivery.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan delivery: %w", err)
	}

	if nextAttemptAt.Valid {
		delivery.NextAttemptAt = &nextAttemptAt.Time
	}
	if leaseOwner.Valid {
		value := leaseOwner.String
		delivery.LeaseOwner = &value
	}
	if leaseExpiresAt.Valid {
		delivery.LeaseExpiresAt = &leaseExpiresAt.Time
	}
	if lastHTTPStatus.Valid {
		value := int(lastHTTPStatus.Int32)
		delivery.LastHTTPStatus = &value
	}
	if lastError.Valid {
		value := lastError.String
		delivery.LastError = &value
	}
	if deliveredAt.Valid {
		delivery.DeliveredAt = &deliveredAt.Time
	}

	return delivery, nil
}

func scanDeliveryWithRelations(scanner interface {
	Scan(dest ...any) error
}) (*domain.DeliveryDetails, error) {
	var nextAttemptAt sql.NullTime
	var leaseOwner sql.NullString
	var leaseExpiresAt sql.NullTime
	var lastHTTPStatus sql.NullInt32
	var lastError sql.NullString
	var deliveredAt sql.NullTime
	var webhookEventTypes []string

	details := &domain.DeliveryDetails{
		Delivery: &domain.Delivery{},
		Event:    &domain.Event{},
		Webhook:  &domain.Webhook{},
	}

	err := scanner.Scan(
		&details.Delivery.ID,
		&details.Delivery.EventID,
		&details.Delivery.WebhookID,
		&details.Delivery.Status,
		&details.Delivery.AttemptCount,
		&details.Delivery.MaxAttempts,
		&nextAttemptAt,
		&leaseOwner,
		&leaseExpiresAt,
		&lastHTTPStatus,
		&lastError,
		&deliveredAt,
		&details.Delivery.CreatedAt,
		&details.Delivery.UpdatedAt,
		&details.Event.ID,
		&details.Event.Source,
		&details.Event.SourceEventID,
		&details.Event.EventType,
		&details.Event.PayloadBody,
		&details.Event.CreatedAt,
		&details.Webhook.ID,
		&details.Webhook.URL,
		&details.Webhook.Secret,
		&details.Webhook.Enabled,
		&webhookEventTypes,
		&details.Webhook.CreatedAt,
		&details.Webhook.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan delivery details: %w", err)
	}

	if nextAttemptAt.Valid {
		details.Delivery.NextAttemptAt = &nextAttemptAt.Time
	}
	if leaseOwner.Valid {
		value := leaseOwner.String
		details.Delivery.LeaseOwner = &value
	}
	if leaseExpiresAt.Valid {
		details.Delivery.LeaseExpiresAt = &leaseExpiresAt.Time
	}
	if lastHTTPStatus.Valid {
		value := int(lastHTTPStatus.Int32)
		details.Delivery.LastHTTPStatus = &value
	}
	if lastError.Valid {
		value := lastError.String
		details.Delivery.LastError = &value
	}
	if deliveredAt.Valid {
		details.Delivery.DeliveredAt = &deliveredAt.Time
	}
	details.Webhook.EventTypes = webhookEventTypes

	return details, nil
}

func scanDeliveryAttempt(scanner interface {
	Scan(dest ...any) error
}) (*domain.DeliveryAttempt, error) {
	var httpStatus sql.NullInt32
	var errorText sql.NullString

	attempt := &domain.DeliveryAttempt{}
	err := scanner.Scan(
		&attempt.ID,
		&attempt.DeliveryID,
		&attempt.AttemptNo,
		&attempt.Outcome,
		&httpStatus,
		&errorText,
		&attempt.DurationMS,
		&attempt.ResponseExcerpt,
		&attempt.StartedAt,
		&attempt.FinishedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("scan delivery attempt: %w", err)
	}

	if httpStatus.Valid {
		value := int(httpStatus.Int32)
		attempt.HTTPStatus = &value
	}
	if errorText.Valid {
		value := errorText.String
		attempt.ErrorText = &value
	}

	return attempt, nil
}
