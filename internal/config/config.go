package config

import (
	"log"
	"os"
	"strconv"
)

type Config struct {
	AppPort            string
	PostgresDSN        string
	RabbitURL          string
	RedisAddr          string
	ESURL              string
	ESIndex            string
	CacheTTLSeconds    int
	SearchRPSPerTenant int
	WorkerConcurrency  int
}

func MustLoad() Config {
	cfg := Config{
		AppPort:     getenv("APP_PORT", "8080"),
		PostgresDSN: mustGetenv("POSTGRES_DSN"),
		RabbitURL:   mustGetenv("RABBITMQ_URL"),
		RedisAddr:   getenv("REDIS_ADDR", "localhost:6379"),
		ESURL:       getenv("ES_URL", "http://localhost:9200"),
		ESIndex:     getenv("ES_INDEX", "documents_v1"),
	}

	cfg.CacheTTLSeconds = atoi(getenv("CACHE_TTL_SECONDS", "20"))
	cfg.SearchRPSPerTenant = atoi(getenv("SEARCH_RPS_PER_TENANT", "100"))
	cfg.WorkerConcurrency = atoi(getenv("WORKER_CONCURRENCY", "4"))

	return cfg
}

func getenv(k, def string) string {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	return v
}

func mustGetenv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("missing env var %s", k)
	}
	return v
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
