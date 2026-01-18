package httpx

import (
	"docsearch/internal/health"

	"github.com/gin-gonic/gin"
)

func NewRouter(h *Handlers, deps health.Deps, rl gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(RequestID())

	// Public health
	r.GET("/health", func(c *gin.Context) {
		dep := deps.Check(c.Request.Context())
		status := "ok"
		for _, v := range dep {
			if v != "ok" {
				status = "degraded"
				break
			}
		}
		c.JSON(200, gin.H{"status": status, "deps": dep})
	})

	// Public search (tenant via query param tenant=... per spec; header also supported)
	if rl != nil {
		r.GET("/search", rl, h.SearchDocuments)
	} else {
		r.GET("/search", h.SearchDocuments)
	}

	// Tenant-scoped CRUD
	tenant := r.Group("/")
	tenant.Use(RequireTenantHeader())
	if rl != nil {
		tenant.Use(rl)
	}
	{
		tenant.POST("/documents", h.PostDocuments)
		tenant.GET("/documents/:id", h.GetDocument)
		tenant.DELETE("/documents/:id", h.DeleteDocument)
	}

	return r
}
