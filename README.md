# README.md — DocSearch (Go + Postgres + RabbitMQ + Elasticsearch + Redis)

A hands-on, end-to-end prototype for **multi-tenant document ingestion + full-text search** at scale.

* **Write path**: API → Postgres (source of truth) → RabbitMQ event → Worker → Elasticsearch (index)
* **Read path**: API `/search` → Elasticsearch → Redis cache (hot queries) + Redis rate limiting (per tenant)

## Features

* ✅ Multi-tenant isolation (`tenant_id` enforced in DB + ES filter)
* ✅ Event-driven indexing (async, resilient to spikes)
* ✅ Idempotent indexing using **Elasticsearch external versioning**
* ✅ Soft delete (DB) + delete from ES via event
* ✅ Search caching (Redis) with `X-Cache: HIT/MISS`
* ✅ Per-tenant rate limiting (Redis)
* ✅ `/health` checks for Postgres, Redis, RabbitMQ, Elasticsearch
* ✅ Fully runnable via Docker Compose + Go binaries

---

## Tech Stack

* Go + Gin (API)
* Postgres (source of truth + versioning + metadata JSONB)  
* RabbitMQ (events: `document.upserted`, `document.deleted`)
* Elasticsearch (search + highlighting)
* Redis (cache + rate limiting)

---

## Repository Structure

```
cmd/
  api/        # HTTP server
  worker/     # event consumer → indexing worker
internal/
  cache/
  config/
  health/
  http/
  queue/
  ratelimit/
  search/
  storage/
  worker/
migrations/
  001_init.sql
docker-compose.yml
README.md
ARCHITECTURE.md
```

---

## Prerequisites

* Docker + Docker Compose
* Go (tested with Go 1.25+)

---

## Step 1: Start Infrastructure

```bash
docker compose up -d
docker compose ps
```

---

## Step 2: Apply DB Migration

```bash
docker exec -i docsearch-postgres psql -U app -d docsearch < migrations/001_init.sql
```

Verify:

```bash
docker exec -it docsearch-postgres psql -U app -d docsearch -c "\d documents"
```

---

## Step 3: Configure Environment Variables

In two separate terminals (worker + api), export these:

```bash
export APP_PORT=8080
export POSTGRES_DSN="postgres://app:app@localhost:5432/docsearch?sslmode=disable"
export RABBITMQ_URL="amqp://guest:guest@localhost:5672/"
export REDIS_ADDR="localhost:6379"
export ES_URL="http://localhost:9200"
export ES_INDEX="documents_v1"
export CACHE_TTL_SECONDS=20
export SEARCH_RPS_PER_TENANT=100
export WORKER_CONCURRENCY=4
```

---

## Step 4: Run Worker (Terminal 1)

```bash
go run ./cmd/worker
```

Expected log:

* `worker started; consuming events...`

---

## Step 5: Run API (Terminal 2)

```bash
go run ./cmd/api
```

Expected log:

* `api listening on :8080`

---

## API Endpoints

### 1) Health

```bash
curl http://localhost:8080/health
```

Example response:

```json
{
  "status": "ok",
  "deps": { "postgres":"ok","redis":"ok","rabbitmq":"ok","elasticsearch":"ok" }
}
```

### 2) Create Document (tenant via header)

```bash
curl -X POST "http://localhost:8080/documents" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: t1" \
  -d '{"title":"Refund policy","content":"refunds within 7 days","metadata":{"source":"wiki"}}'
```

### 3) Get Document

```bash
curl -H "X-Tenant-Id: t1" "http://localhost:8080/documents/<ID>"
```

### 4) Delete Document (soft delete + async ES delete)

```bash
curl -X DELETE -H "X-Tenant-Id: t1" "http://localhost:8080/documents/<ID>"
```

### 5) Search (tenant via query param per spec; header also supported)

```bash
curl -i "http://localhost:8080/search?q=refund&tenant=t1"
```

Run twice to see caching:

* 1st: `X-Cache: MISS`
* 2nd: `X-Cache: HIT`

---

## Demo Script (Recommended)

```bash
# Health
curl http://localhost:8080/health

# Create
DOC_ID=$(curl -s -X POST "http://localhost:8080/documents" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: t1" \
  -d '{"title":"Refund policy","content":"refunds within 7 days"}' | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
echo $DOC_ID

# Search (MISS then HIT)
curl -i "http://localhost:8080/search?q=refund&tenant=t1"
curl -i "http://localhost:8080/search?q=refund&tenant=t1"

# Delete and verify disappears
curl -X DELETE -H "X-Tenant-Id: t1" "http://localhost:8080/documents/$DOC_ID"
sleep 1
curl -i "http://localhost:8080/search?q=refund&tenant=t1"
```

---

## Rate Limit Test

```bash
for i in $(seq 1 130); do
  curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8080/search?q=refund&tenant=t1"
done | tail
```

Expect some `429` once requests exceed `SEARCH_RPS_PER_TENANT`.

---

## Notes / Trade-offs (Prototype vs Production)

* **Async indexing** improves API latency and resilience to spikes.
* **At-least-once delivery** means duplicates are possible → handled via ES external versioning.
* For production-hardening:

  * Outbox pattern (avoid DB write + publish inconsistency)
  * DLQ for poison messages
  * Bulk indexing + batching in worker
  * Observability (structured logs, tracing, metrics)
  * Elasticsearch shard/replica strategy and index lifecycle

See `ARCHITECTURE.md` for HLD/LLD and scaling notes.

---

## Build & Tests

```bash
go test ./...
```

(Optional) build binaries:

```bash
go build ./cmd/api
go build ./cmd/worker
```
