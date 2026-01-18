package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const TenantKey = "tenant_id"

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader("X-Request-Id")
		if rid == "" {
			rid = uuid.NewString()
		}
		c.Header("X-Request-Id", rid)
		c.Set("request_id", rid)
		c.Next()
	}
}

func RequireTenantHeader() gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant := c.GetHeader("X-Tenant-Id")
		if tenant == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "missing X-Tenant-Id header"})
			return
		}
		c.Set(TenantKey, tenant)
		c.Next()
	}
}

func TenantID(c *gin.Context) string {
	v, ok := c.Get(TenantKey)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}
