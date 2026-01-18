package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"docsearch/internal/config"
	"docsearch/internal/queue"
	"docsearch/internal/search"
	"docsearch/internal/storage"
	"docsearch/internal/worker"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.MustLoad()

	// Postgres
	pg, err := storage.NewPostgres(ctx, cfg.PostgresDSN)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pg.Pool.Close()

	store := storage.NewPostgresDocumentStore(pg.Pool)

	// Elasticsearch
	es, err := search.NewElastic(cfg.ESURL, cfg.ESIndex)
	if err != nil {
		log.Fatalf("elasticsearch client: %v", err)
	}
	if err := es.EnsureIndex(ctx); err != nil {
		log.Fatalf("ensure index: %v", err)
	}

	// RabbitMQ
	rm, err := queue.NewRabbitMQ(cfg.RabbitURL, queue.DefaultExchange, queue.DefaultQueue)
	if err != nil {
		log.Fatalf("rabbitmq: %v", err)
	}
	defer rm.Close()

	consumer := queue.NewRabbitConsumer(rm)
	h := worker.NewHandler(store, es)

	// graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("shutdown signal received")
		cancel()
	}()

	log.Println("worker started; consuming events...")
	err = consumer.Run(ctx, func(c context.Context, evt queue.Event) error {
		// per-message timeout (prevents stuck calls)
		msgCtx, msgCancel := context.WithTimeout(c, 10*time.Second)
		defer msgCancel()

		log.Printf("event: %s", evt.String())
		return h.Handle(msgCtx, evt)
	}, cfg.WorkerConcurrency)

	if err != nil {
		log.Fatalf("consumer run: %v", err)
	}
	log.Println("worker stopped")
}
