package queue

import "time"

type EventType string

const (
	EventDocumentUpserted EventType = "document.upserted"
	EventDocumentDeleted  EventType = "document.deleted"
)

type Event struct {
	EventID    string    `json:"eventId"`
	Type       EventType `json:"type"`
	TenantID   string    `json:"tenantId"`
	DocumentID string    `json:"documentId"`
	Version    int       `json:"version"`
	OccurredAt time.Time `json:"occurredAt"`
}
