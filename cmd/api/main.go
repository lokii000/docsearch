package main

import (
	"context"
	"log"
	"time"

	"docsearch/internal/cache"
	"docsearch/internal/config"
	"docsearch/internal/health"
	httpx "docsearch/internal/http"
	"docsearch/internal/queue"
	"docsearch/internal/ratelimit"
	"docsearch/internal/search"
	"docsearch/internal/storage"

	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.MustLoad()
	ctx := context.Background()

	// Postgres
	pg, err := storage.NewPostgres(ctx, cfg.PostgresDSN)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pg.Pool.Close()
	store := storage.NewPostgresDocumentStore(pg.Pool)

	// RabbitMQ publisher
	rm, err := queue.NewRabbitMQ(cfg.RabbitURL, queue.DefaultExchange, queue.DefaultQueue)
	if err != nil {
		log.Fatalf("rabbitmq: %v", err)
	}
	defer rm.Close()
	pub := queue.NewRabbitPublisher(rm)

	// Redis
	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})

	// Cache + RateLimiter
	c := cache.NewRedisCache(rdb)
	lim := ratelimit.NewFixedWindowLimiter(rdb, cfg.SearchRPSPerTenant, time.Second)
	rlmw := httpx.RateLimitPerTenant(lim)

	// Elasticsearch
	es, err := search.NewElastic(cfg.ESURL, cfg.ESIndex)
	if err != nil {
		log.Fatalf("elasticsearch: %v", err)
	}
	if err := es.EnsureIndex(ctx); err != nil {
		log.Fatalf("ensure index: %v", err)
	}

	// Handlers
	h := &httpx.Handlers{
		Store:    store,
		Pub:      pub,
		Search:   es,
		Cache:    c,
		CacheTTL: time.Duration(cfg.CacheTTLSeconds) * time.Second,
	}

	// Health deps
	deps := health.Deps{
		PG:        pg.Pool,
		Redis:     rdb,
		ESURL:     cfg.ESURL,
		RabbitURL: cfg.RabbitURL,
	}

	router := httpx.NewRouter(h, deps, rlmw)

	addr := ":" + cfg.AppPort
	log.Printf("api listening on %s", addr)
	if err := router.Run(addr); err != nil {
		log.Fatalf("server: %v", err)
	}
}
