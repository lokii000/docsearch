package httpx

import (
	"net/http"

	"docsearch/internal/ratelimit"

	"github.com/gin-gonic/gin"
)

func TenantFromQueryOrHeader(c *gin.Context) string {
	if t := c.Query("tenant"); t != "" {
		return t
	}
	return c.GetHeader("X-Tenant-Id")
}

func RateLimitPerTenant(lim ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if lim == nil {
			c.Next()
			return
		}

		tenant := TenantFromQueryOrHeader(c)
		if tenant == "" {
			c.Next()
			return
		}

		ok, err := lim.Allow(c.Request.Context(), tenant)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "rate limiter error"})
			return
		}
		if !ok {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			return
		}

		c.Next()
	}
}
