package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/elastic/go-elasticsearch/v8/esapi"
)

type IndexedDocument struct {
	TenantID  string         `json:"tenant_id"`
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Content   string         `json:"content"`
	Metadata  map[string]any `json:"metadata"`
	Version   int            `json:"version"`
	UpdatedAt time.Time      `json:"updated_at"`
}

func (e *Elastic) Upsert(ctx context.Context, doc IndexedDocument) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}

	ver := doc.Version
	req := esapi.IndexRequest{
		Index:       e.Index,
		DocumentID:  e.docKey(doc.TenantID, doc.ID),
		Body:        bytes.NewReader(b),
		Version:     &ver,
		VersionType: "external",
		Refresh:     "false",
	}

	res, err := req.Do(ctx, e.Client)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusConflict {
		return nil // older/duplicate event
	}
	if res.IsError() {
		rb, _ := io.ReadAll(res.Body)
		return fmt.Errorf("es upsert error status=%d body=%s", res.StatusCode, string(rb))
	}
	return nil
}

func (e *Elastic) Delete(ctx context.Context, tenantID, id string, version int) error {
	ver := version
	req := esapi.DeleteRequest{
		Index:       e.Index,
		DocumentID:  e.docKey(tenantID, id),
		Version:     &ver,
		VersionType: "external",
		Refresh:     "false",
	}

	res, err := req.Do(ctx, e.Client)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusConflict {
		return nil
	}
	if res.IsError() {
		rb, _ := io.ReadAll(res.Body)
		return fmt.Errorf("es delete error status=%d body=%s", res.StatusCode, string(rb))
	}
	return nil
}

func (e *Elastic) docKey(tenantID, id string) string {
	return tenantID + ":" + id
}
