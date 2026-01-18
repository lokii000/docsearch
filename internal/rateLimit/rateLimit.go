package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter interface {
	Allow(ctx context.Context, tenantID string) (bool, error)
}

type FixedWindowLimiter struct {
	rdb        *redis.Client
	limit      int
	windowSize time.Duration
	prefix     string
}

func NewFixedWindowLimiter(rdb *redis.Client, limit int, windowSize time.Duration) *FixedWindowLimiter {
	return &FixedWindowLimiter{
		rdb:        rdb,
		limit:      limit,
		windowSize: windowSize,
		prefix:     "rl",
	}
}

func (l *FixedWindowLimiter) Allow(ctx context.Context, tenantID string) (bool, error) {
	if l.limit <= 0 {
		return true, nil
	}

	now := time.Now().Unix()
	win := now / int64(l.windowSize.Seconds())
	key := fmt.Sprintf("%s:%s:%d", l.prefix, tenantID, win)

	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, l.windowSize+2*time.Second) // small buffer
	_, err := pipe.Exec(ctx)
	if err != nil {
		return false, err
	}

	return int(incr.Val()) <= l.limit, nil
}
