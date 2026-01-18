package storage

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DocumentStore interface {
	Create(ctx context.Context, tenantID string, title string, content string, metadata map[string]any) (Document, error)
	Get(ctx context.Context, tenantID string, id string) (Document, error)
	SoftDelete(ctx context.Context, tenantID string, id string) (Document, error)
	GetForIndex(ctx context.Context, tenantID string, id string) (Document, error)
}

type PostgresDocumentStore struct {
	pool *pgxpool.Pool
}

func NewPostgresDocumentStore(pool *pgxpool.Pool) *PostgresDocumentStore {
	return &PostgresDocumentStore{pool: pool}
}

func (s *PostgresDocumentStore) Create(ctx context.Context, tenantID, title, content string, metadata map[string]any) (Document, error) {
	if metadata == nil {
		metadata = map[string]any{}
	}

	docID := uuid.New()
	metaBytes, err := json.Marshal(metadata)
	if err != nil {
		return Document{}, err
	}

	const q = `
INSERT INTO documents (tenant_id, id, title, content, metadata)
VALUES ($1, $2, $3, $4, $5)
RETURNING tenant_id, id, title, content, metadata, version, created_at, updated_at, deleted_at;
`
	var (
		doc       Document
		metaRaw   []byte
		deletedAt *time.Time
	)

	row := s.pool.QueryRow(ctx, q, tenantID, docID, title, content, metaBytes)
	if err := row.Scan(
		&doc.TenantID,
		&doc.ID,
		&doc.Title,
		&doc.Content,
		&metaRaw,
		&doc.Version,
		&doc.CreatedAt,
		&doc.UpdatedAt,
		&deletedAt,
	); err != nil {
		return Document{}, err
	}

	doc.DeletedAt = deletedAt
	if err := json.Unmarshal(metaRaw, &doc.Metadata); err != nil {
		return Document{}, err
	}

	return doc, nil
}

func (s *PostgresDocumentStore) Get(ctx context.Context, tenantID, id string) (Document, error) {
	const q = `
SELECT tenant_id, id, title, content, metadata, version, created_at, updated_at, deleted_at
FROM documents
WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL;
`
	return s.getByQuery(ctx, q, tenantID, id)
}

func (s *PostgresDocumentStore) GetForIndex(ctx context.Context, tenantID, id string) (Document, error) {
	const q = `
SELECT tenant_id, id, title, content, metadata, version, created_at, updated_at, deleted_at
FROM documents
WHERE tenant_id = $1 AND id = $2;
`
	return s.getByQuery(ctx, q, tenantID, id)
}

func (s *PostgresDocumentStore) SoftDelete(ctx context.Context, tenantID, id string) (Document, error) {
	const q = `
UPDATE documents
SET
  deleted_at = COALESCE(deleted_at, now()),
  version = CASE WHEN deleted_at IS NULL THEN version + 1 ELSE version END
WHERE tenant_id = $1 AND id = $2
RETURNING tenant_id, id, title, content, metadata, version, created_at, updated_at, deleted_at;
`
	return s.getByQuery(ctx, q, tenantID, id)
}

func (s *PostgresDocumentStore) getByQuery(ctx context.Context, q, tenantID, id string) (Document, error) {
	var (
		doc       Document
		metaRaw   []byte
		deletedAt *time.Time
	)

	row := s.pool.QueryRow(ctx, q, tenantID, id)
	err := row.Scan(
		&doc.TenantID,
		&doc.ID,
		&doc.Title,
		&doc.Content,
		&metaRaw,
		&doc.Version,
		&doc.CreatedAt,
		&doc.UpdatedAt,
		&deletedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return Document{}, ErrNotFound
		}
		return Document{}, err
	}

	doc.DeletedAt = deletedAt
	if err := json.Unmarshal(metaRaw, &doc.Metadata); err != nil {
		return Document{}, err
	}
	return doc, nil
}
