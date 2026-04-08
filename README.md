# Webhooks Delivery Service

Reliable webhook delivery service in Go 1.25.3 with PostgreSQL durability, idempotent event ingest, signed outbound requests, retries with exponential backoff, and delivery history/debug surfaces.

## Features

- Register webhook endpoints with subscribed event types and a per-webhook signing secret
- Accept internal events through HTTP and fan them out durably
- Persist events, deliveries, attempts, leases, and retry state in PostgreSQL
- Deliver signed webhook POSTs with `X-Hub-Signature-256`
- Retry network errors, timeouts, `408`, `429`, and `5xx` with exponential backoff + jitter
- Avoid duplicate logical deliveries with unique `(event_id, webhook_id)` fanout rows
- Expose health and Prometheus metrics endpoints

## Project Structure

- `cmd/server`: thin bootstrap entrypoint
- `cmd/migrate`: tiny local migration CLI over goose
- `internal/app`: config, goose migration runner, HTTP server wiring, graceful shutdown
- `internal/api/*`: HTTP DTOs, handlers, mapping, request decoding
- `internal/domain`: domain entities and delivery state
- `internal/service`: business logic, validation, metrics, delivery engine
- `internal/repository`: PostgreSQL store and durable queue semantics
- `pkg/*`: shared helpers for HMAC signing, backoff, and HTTP utilities
- `db/migrations`: обычные goose SQL migrations

## Quickstart

### Docker Compose

```bash
make up
```

Service endpoints:

- API: `http://localhost:8080`
- Metrics: `http://localhost:8080/metrics`
- Health: `http://localhost:8080/healthz`

Useful follow-up commands:

```bash
make logs
make down
```

### Local Run

1. Start PostgreSQL locally.
2. Create `.env` from the example (from the repository root):

   ```bash
   cp .env.example .env
   ```

3. `make run` and `make migrate-*` load `.env` from the **current working directory** (usually the repo root) before reading configuration. Variables already set in your shell take precedence over `.env`.
4. Make sure `MIGRATIONS_DIR` points to the migrations folder if you run outside the repo root.
5. Apply migrations if you want to run them manually:

```bash
make migrate-up
```

6. Run:

```bash
make run
```

`goose` migrations are also applied automatically on startup from `MIGRATIONS_DIR`, so `make migrate-up` is optional for normal app boot.

## Make Targets

```bash
make help
make build
make test
make race
make fmt
make tidy
make migrate-status
make migrate-down
make migrate-reset
make migrate-create NAME=add_new_table
```

`make migrate-*` uses the local `cmd/migrate` wrapper, not the upstream `goose` CLI package, so the workflow stays small and Postgres-only.

## API Examples

### Register a webhook

```bash
curl -X POST http://localhost:8080/v1/webhooks \
  -H 'Content-Type: application/json' \
  -d '{
    "url": "https://webhook.site/your-id",
    "event_types": ["order.created", "invoice.paid"],
    "secret": "supersecret",
    "enabled": true
  }'
```

### List webhooks

```bash
curl http://localhost:8080/v1/webhooks
```

### Ingest an internal event

```bash
curl -X POST http://localhost:8080/v1/events \
  -H 'Content-Type: application/json' \
  -d '{
    "source": "billing",
    "source_event_id": "evt_123",
    "event_type": "order.created",
    "payload": {
      "order_id": "ord_42",
      "amount": 1999,
      "currency": "USD"
    }
  }'
```

### Inspect event deliveries

```bash
curl http://localhost:8080/v1/events/<event-id>/deliveries
```

### Inspect a delivery and its attempts

```bash
curl http://localhost:8080/v1/deliveries/<delivery-id>
```

## Outbound Webhook Format

Each delivery is sent as `POST` with the original canonical JSON payload and these headers:

- `Content-Type: application/json`
- `X-Webhook-Event: <event_type>`
- `X-Webhook-Delivery: <delivery_id>`
- `X-Webhook-Timestamp: <RFC3339 timestamp>`
- `X-Hub-Signature-256: sha256=<hex hmac>`

The HMAC is computed over the exact bytes stored in `events.payload_body`.

## Schema

The primary schema lives in [`db/migrations/001_init.sql`]

- `webhooks`
- `webhook_subscriptions`
- `events`
- `deliveries`
- `delivery_attempts`
- `goose_db_version`

Important uniqueness constraints:

- `events (source, source_event_id)`
- `deliveries (event_id, webhook_id)`
- `delivery_attempts (delivery_id, attempt_no)`

## Reliability Model

- Event ingest is idempotent on `(source, source_event_id)`.
- Fanout inserts one logical delivery row per `(event, webhook)`.
- Pollers claim work with `FOR UPDATE SKIP LOCKED` and a lease (`lease_owner`, `lease_expires_at`).
- Workers use a bounded in-memory queue for backpressure. If the queue is full, new work simply remains durable in PostgreSQL.
- Expired leases are periodically recovered back to `retryable`.
- Successful `2xx` responses mark a delivery as `delivered`.
- Retryable failures are network errors, timeouts, `408`, `429`, and `5xx`.
- Other `4xx` responses are treated as terminal and move the delivery to `dead`.

## Exactly-Once Caveat

Inside the service, duplicate logical deliveries are prevented by the unique `(event_id, webhook_id)` constraint and every retry reuses the same `delivery_id`.

Across the network, true end-to-end exactly-once is not possible over plain HTTP when the sender cannot distinguish “receiver processed it but the connection died” from “receiver never saw it”. The practical mitigation is:

- stable `X-Webhook-Delivery`
- receiver-side deduplication keyed by that ID
- durable delivery history on the sender side

## Observability

- Structured logs via `log/slog`
- `GET /healthz`
- `GET /metrics`

Exposed metrics include:

- `events_accepted_total`
- `events_deduplicated_total`
- `deliveries_claimed_total`
- `delivery_attempts_total{outcome}`
- `deliveries_ready`
- `deliveries_inflight`
- `delivery_duration_seconds`
- `retry_delay_seconds`
- `lease_recovered_total`

## Tests

Run:

```bash
go test ./...
go test -race ./...
```

Current tests cover:

- event/webhook validation and payload normalization
- HMAC signing
- exponential backoff calculation
- worker behavior for success, retryable HTTP errors, timeouts, and terminal `4xx`

## Architectural Notes

### How this scales from day one

- PostgreSQL is the source of truth for registrations, idempotency keys, queue state, leases, and audit history.
- The service separates ingest from delivery execution: intake writes durable rows, workers pull asynchronously.
- `FOR UPDATE SKIP LOCKED` enables multiple app instances to compete safely for ready deliveries.
- Backpressure is explicit: the in-memory queue is bounded, while backlog remains durable in the database.
- The HTTP client uses pooled connections and strict per-request timeouts.

### What happens at 100k deliveries per second

This implementation is intentionally a strong single-service foundation, not the final topology for that scale. The next steps would be:

- move event ingest/fanout onto Kafka or NATS
- shard by tenant or `webhook_id`
- partition `deliveries` and `delivery_attempts`
- separate hot delivery state from long-term attempt history
- run multiple poller/worker nodes per shard
- isolate noisy endpoints with per-webhook or per-tenant rate controls

The current design already keeps those seams explicit, so the broker can be introduced without rewriting the domain model or API layer.
