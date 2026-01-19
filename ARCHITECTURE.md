# ARCHITECTURE.md — DocSearch (HLD + LLD)

## 1) Problem Statement

Build a system to:

* Ingest documents for multiple tenants
* Provide fast full-text search across millions of documents
* Keep API responsive under indexing spikes
* Support delete/update consistency between source-of-truth and search index

---

## 2) High Level Design

### Components

1. **API Service (Go + Gin)**

* CRUD for documents in Postgres
* Publishes indexing events to RabbitMQ
* Serves `/search` with caching + rate limits

2. **Postgres**

* Source of truth
* Stores document content + metadata
* Maintains `version` and `deleted_at`

3. **RabbitMQ**

* Async indexing event broker
* Exchange: `docsearch.events` (topic)
* Queue: `docsearch.indexing`
* Routing keys:

  * `document.upserted`
  * `document.deleted`

4. **Worker Service**

* Consumes events
* Loads document from Postgres
* Upserts/deletes into Elasticsearch
* Uses external versioning for idempotency + ordering

5. **Elasticsearch**

* Full-text search index with highlighting
* Filter by tenant_id

6. **Redis**

* Cache for search results
* Per-tenant rate limiting

---

### HLD Flow

#### Write Path (Create/Delete)

```
Client
  │
  │ POST /documents (X-Tenant-Id)
  ▼
API ──► Postgres (insert/update, version++)
  │
  │ publish {tenant, docId, version, type}
  ▼
RabbitMQ
  ▼
Worker ──► Postgres (GetForIndex)
  │
  ├─ deleted → ES Delete (external version)
  └─ active  → ES Upsert (external version)
```

#### Read Path (Search)

```
Client
  │ GET /search?q=...&tenant=...
  ▼
API
  │ 1) Rate limit per tenant (Redis)
  │ 2) Cache lookup (Redis)
  ├─ HIT  → return cached JSON
  └─ MISS → Elasticsearch search → cache → return
```

---

## 3) Data Model

### Postgres Table: `documents`

Primary key enforces tenant isolation:

* `PRIMARY KEY (tenant_id, id)`

Columns:

* `tenant_id TEXT`
* `id UUID`
* `title TEXT`
* `content TEXT`
* `metadata JSONB`
* `version INT`
* `deleted_at TIMESTAMPTZ`
* `created_at`, `updated_at`

Why JSONB metadata:

* Flexible schema per tenant without migrations
* Still queryable in SQL if needed

---

## 4) Elasticsearch Index Strategy

### Mapping (summary)

* `tenant_id`: keyword (filter)
* `title`, `content`: text (full-text)
* `metadata`: object
* `version`: long
* `updated_at`: date

### Document ID

* Single shared index
* ES document ID is `tenantID:docID` to avoid collisions
* Search always includes `tenant_id` filter

---

## 5) Idempotency & Ordering (Critical)

At-least-once delivery can produce duplicates and out-of-order messages.

Solution: **Elasticsearch external versioning**

* Upsert: `version_type=external` + `version=<doc.version>`
* Delete: `version_type=external` + `version=<doc.version>`

Effect:

* Late/duplicate older events return 409 conflict and are ignored safely.
* Newer versions always win.

---

## 6) Low Level Design (LLD)

### API Service Modules

* `internal/storage`

  * `DocumentStore` interface
  * `PostgresDocumentStore` implementation
  * `Create`, `Get`, `GetForIndex`, `SoftDelete`
* `internal/queue`

  * Event schema + RabbitMQ bootstrap + publisher
* `internal/search`

  * `EnsureIndex`, `Upsert`, `Delete`, `Search`
* `internal/cache`

  * Redis get/set wrapper
* `internal/ratelimit`

  * Redis fixed-window limiter
* `internal/http`

  * Gin router + middleware
  * Tenant from header (`/documents`) and query param (`/search`)
  * `/health`, `/documents`, `/search`

### Worker Service Modules

* `internal/queue` consumer (QoS prefetch = concurrency)
* `internal/worker` handler:

  * fetch from DB
  * upsert/delete ES based on state/event type

---

## 7) Backpressure & Scaling Notes

If consumer lag increases:

* Scale worker replicas horizontally
* Increase worker concurrency
* Add batching + ES `_bulk` indexing
* Add DLQ for poison messages
* Consider multiple queues (sharding by tenant hash) if needed

For very large scale:

* Elasticsearch shard/replica tuning
* Optional tenant-aware routing or index-per-tenant for giant tenants
* Observability: metrics (queue depth, lag, ES errors), tracing, structured logs

---

## 8) Consistency Improvements (Production)

Prototype risk:

* DB write succeeds but event publish fails (or vice versa).

Production pattern:

* **Outbox pattern**: write doc + outbox event in same DB transaction, publish reliably from outbox.

---

## 9) Security (Production)

* Auth (JWT/API keys)
* Tenant derived from auth claims, not headers
* Payload limits + validation + audit logs
