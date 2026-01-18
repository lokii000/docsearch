package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	es8 "github.com/elastic/go-elasticsearch/v8"
)

type Elastic struct {
	Client *es8.Client
	Index  string
}

func NewElastic(esURL string, index string) (*Elastic, error) {
	cfg := es8.Config{Addresses: []string{esURL}}
	c, err := es8.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	return &Elastic{Client: c, Index: index}, nil
}

func (e *Elastic) EnsureIndex(ctx context.Context) error {
	res, err := e.Client.Indices.Exists([]string{e.Index}, e.Client.Indices.Exists.WithContext(ctx))
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusOK {
		return nil
	}
	if res.StatusCode != http.StatusNotFound {
		b, _ := io.ReadAll(res.Body)
		return fmt.Errorf("indices.exists status=%d body=%s", res.StatusCode, string(b))
	}

	body := map[string]any{
		"settings": map[string]any{
			"number_of_shards":   1,
			"number_of_replicas": 0,
		},
		"mappings": map[string]any{
			"properties": map[string]any{
				"tenant_id": map[string]any{"type": "keyword"},
				"id":        map[string]any{"type": "keyword"},
				"title":     map[string]any{"type": "text"},
				"content":   map[string]any{"type": "text"},
				"metadata":  map[string]any{"type": "object", "enabled": true},
				"version":   map[string]any{"type": "long"},
				"updated_at": map[string]any{
					"type": "date",
				},
			},
		},
	}

	b, _ := json.Marshal(body)
	createRes, err := e.Client.Indices.Create(
		e.Index,
		e.Client.Indices.Create.WithContext(ctx),
		e.Client.Indices.Create.WithBody(bytes.NewReader(b)),
	)
	if err != nil {
		return err
	}
	defer createRes.Body.Close()

	if createRes.IsError() {
		rb, _ := io.ReadAll(createRes.Body)
		return fmt.Errorf("indices.create status=%d body=%s", createRes.StatusCode, string(rb))
	}
	return nil
}
