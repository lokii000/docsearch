package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"docsearch/internal/cache"
	"docsearch/internal/queue"
	"docsearch/internal/search"
	"docsearch/internal/storage"

	"github.com/gin-gonic/gin"
)

type Handlers struct {
	Store    storage.DocumentStore
	Pub      queue.Publisher
	Search   *search.Elastic
	Cache    cache.Cache
	CacheTTL time.Duration
}

type createDocumentRequest struct {
	Title    string         `json:"title"`
	Content  string         `json:"content"`
	Metadata map[string]any `json:"metadata"`
	Tags     []string       `json:"tags"`
}

func (h *Handlers) PostDocuments(c *gin.Context) {
	tenant := TenantID(c)

	var req createDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if req.Title == "" || req.Content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title and content are required"})
		return
	}

	meta := req.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	if len(req.Tags) > 0 {
		meta["tags"] = req.Tags
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	doc, err := h.Store.Create(ctx, tenant, req.Title, req.Content, meta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create document"})
		return
	}

	evt := queue.NewUpsertEvent(doc.TenantID, doc.ID, doc.Version)
	if err := h.Pub.PublishEvent(ctx, evt); err != nil {
		c.JSON(http.StatusAccepted, gin.H{
			"id":       doc.ID,
			"tenantId": doc.TenantID,
			"version":  doc.Version,
			"status":   "CREATED_BUT_INDEX_EVENT_FAILED",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":       doc.ID,
		"tenantId": doc.TenantID,
		"version":  doc.Version,
		"status":   "QUEUED_FOR_INDEX",
	})
}

func (h *Handlers) GetDocument(c *gin.Context) {
	tenant := TenantID(c)
	id := c.Param("id")

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	doc, err := h.Store.Get(ctx, tenant, id)
	if err != nil {
		if err == storage.ErrNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch document"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

func (h *Handlers) DeleteDocument(c *gin.Context) {
	tenant := TenantID(c)
	id := c.Param("id")

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	doc, err := h.Store.SoftDelete(ctx, tenant, id)
	if err != nil {
		if err == storage.ErrNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete document"})
		return
	}

	evt := queue.NewDeleteEvent(doc.TenantID, doc.ID, doc.Version)
	if err := h.Pub.PublishEvent(ctx, evt); err != nil {
		c.JSON(http.StatusAccepted, gin.H{
			"id":       doc.ID,
			"tenantId": doc.TenantID,
			"version":  doc.Version,
			"status":   "DELETED_BUT_INDEX_EVENT_FAILED",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":       doc.ID,
		"tenantId": doc.TenantID,
		"version":  doc.Version,
		"status":   "QUEUED_FOR_DELETE",
	})
}

func (h *Handlers) SearchDocuments(c *gin.Context) {
	tenant := TenantFromQueryOrHeader(c)
	if tenant == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing tenant (use tenant query param or X-Tenant-Id header)"})
		return
	}

	q := c.Query("q")
	if q == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing q"})
		return
	}

	if h.Search == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "search not configured"})
		return
	}

	size := 10
	cacheKey := "search:" + tenant + ":" + q + ":size=10"

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	if h.Cache != nil {
		if val, ok, err := h.Cache.Get(ctx, cacheKey); err == nil && ok {
			c.Header("X-Cache", "HIT")
			c.Data(http.StatusOK, "application/json", []byte(val))
			return
		}
	}

	res, err := h.Search.Search(ctx, tenant, q, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "search failed"})
		return
	}

	b, _ := json.Marshal(res)

	if h.Cache != nil {
		_ = h.Cache.Set(ctx, cacheKey, string(b), h.CacheTTL)
	}

	c.Header("X-Cache", "MISS")
	c.Data(http.StatusOK, "application/json", b)
}
