package health

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
)

type Deps struct {
	PG        *pgxpool.Pool
	Redis     *redis.Client
	ESURL     string
	RabbitURL string
}

func (d Deps) Check(ctx context.Context) map[string]string {
	out := map[string]string{}

	// Postgres
	if d.PG != nil {
		c, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()
		if err := d.PG.Ping(c); err != nil {
			out["postgres"] = "down"
		} else {
			out["postgres"] = "ok"
		}
	}

	// Redis
	if d.Redis != nil {
		c, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()
		if err := d.Redis.Ping(c).Err(); err != nil {
			out["redis"] = "down"
		} else {
			out["redis"] = "ok"
		}
	}

	// Elasticsearch
	if d.ESURL != "" {
		c, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(c, http.MethodGet, d.ESURL, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode >= 400 {
			out["elasticsearch"] = "down"
		} else {
			out["elasticsearch"] = "ok"
		}
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
	}

	// RabbitMQ (simple dial)
	if d.RabbitURL != "" {
		c, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()

		conn, err := amqp.DialConfig(d.RabbitURL, amqp.Config{
			Dial: func(network, addr string) (net.Conn, error) {
				var nd net.Dialer
				nd.Timeout = 1 * time.Second
				return nd.DialContext(c, network, addr)
			},
		})
		if err != nil {
			out["rabbitmq"] = "down"
		} else {
			out["rabbitmq"] = "ok"
			_ = conn.Close()
		}
	}

	return out
}
