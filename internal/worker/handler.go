package worker

import (
	"context"
	"time"

	"docsearch/internal/queue"
	"docsearch/internal/search"
	"docsearch/internal/storage"
)

type Handler struct {
	Store  storage.DocumentStore
	Search *search.Elastic
}

func NewHandler(store storage.DocumentStore, es *search.Elastic) *Handler {
	return &Handler{Store: store, Search: es}
}

func (h *Handler) Handle(ctx context.Context, evt queue.Event) error {
	doc, err := h.Store.GetForIndex(ctx, evt.TenantID, evt.DocumentID)
	if err != nil {
		// If doc not found in DB, safest action is to delete from ES (cleanup).
		if err == storage.ErrNotFound {
			return h.Search.Delete(ctx, evt.TenantID, evt.DocumentID, evt.Version)
		}
		return err
	}

	// If doc is deleted in DB OR event is delete → delete from ES
	if doc.DeletedAt != nil || evt.Type == queue.EventDocumentDeleted {
		return h.Search.Delete(ctx, evt.TenantID, evt.DocumentID, doc.Version)
	}

	// Upsert into ES (idempotent with external version)
	idx := search.IndexedDocument{
		TenantID:  doc.TenantID,
		ID:        doc.ID,
		Title:     doc.Title,
		Content:   doc.Content,
		Metadata:  doc.Metadata,
		Version:   doc.Version,
		UpdatedAt: doc.UpdatedAt,
	}

	// minor: ensure UpdatedAt is set even if zero (shouldn’t happen)
	if idx.UpdatedAt.IsZero() {
		idx.UpdatedAt = time.Now().UTC()
	}

	return h.Search.Upsert(ctx, idx)
}
