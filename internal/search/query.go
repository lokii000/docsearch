package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
)

type Hit struct {
	ID         string   `json:"id"`
	Score      float64  `json:"score"`
	Title      string   `json:"title"`
	Highlights []string `json:"highlights,omitempty"`
}

type SearchResult struct {
	TenantID string `json:"tenantId"`
	Query    string `json:"query"`
	TookMs   int64  `json:"tookMs"`
	Hits     []Hit  `json:"hits"`
}

func (e *Elastic) Search(ctx context.Context, tenantID, q string, size int) (SearchResult, error) {
	if size <= 0 || size > 50 {
		size = 10
	}

	body := map[string]any{
		"size": size,
		"query": map[string]any{
			"bool": map[string]any{
				"filter": []any{
					map[string]any{"term": map[string]any{"tenant_id": tenantID}},
				},
				"must": []any{
					map[string]any{
						"multi_match": map[string]any{
							"query":  q,
							"fields": []string{"title^2", "content"},
						},
					},
				},
			},
		},
		"highlight": map[string]any{
			"fields": map[string]any{
				"title":   map[string]any{},
				"content": map[string]any{},
			},
		},
	}

	b, _ := json.Marshal(body)
	res, err := e.Client.Search(
		e.Client.Search.WithContext(ctx),
		e.Client.Search.WithIndex(e.Index),
		e.Client.Search.WithBody(bytes.NewReader(b)),
	)
	if err != nil {
		return SearchResult{}, err
	}
	defer res.Body.Close()

	if res.IsError() {
		rb, _ := io.ReadAll(res.Body)
		return SearchResult{}, fmt.Errorf("es search error status=%d body=%s", res.StatusCode, string(rb))
	}

	var raw struct {
		Took int64 `json:"took"`
		Hits struct {
			Hits []struct {
				ID     string  `json:"_id"`
				Score  float64 `json:"_score"`
				Source struct {
					Title string `json:"title"`
				} `json:"_source"`
				Highlight map[string][]string `json:"highlight"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return SearchResult{}, err
	}

	out := SearchResult{
		TenantID: tenantID,
		Query:    q,
		TookMs:   raw.Took,
		Hits:     make([]Hit, 0, len(raw.Hits.Hits)),
	}

	for _, h := range raw.Hits.Hits {
		item := Hit{
			ID:    h.ID,
			Score: h.Score,
			Title: h.Source.Title,
		}
		if h.Highlight != nil {
			if v, ok := h.Highlight["title"]; ok {
				item.Highlights = append(item.Highlights, v...)
			}
			if v, ok := h.Highlight["content"]; ok {
				item.Highlights = append(item.Highlights, v...)
			}
		}
		out.Hits = append(out.Hits, item)
	}
	return out, nil
}
