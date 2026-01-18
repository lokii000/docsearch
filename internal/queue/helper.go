package queue

import (
	"time"

	"github.com/google/uuid"
)

func NewUpsertEvent(tenantID, docID string, version int) Event {
	return Event{
		EventID:    uuid.NewString(),
		Type:       EventDocumentUpserted,
		TenantID:   tenantID,
		DocumentID: docID,
		Version:    version,
		OccurredAt: time.Now().UTC(),
	}
}

func NewDeleteEvent(tenantID, docID string, version int) Event {
	return Event{
		EventID:    uuid.NewString(),
		Type:       EventDocumentDeleted,
		TenantID:   tenantID,
		DocumentID: docID,
		Version:    version,
		OccurredAt: time.Now().UTC(),
	}
}
