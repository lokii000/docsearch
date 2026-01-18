package queue

import (
	"context"
	"encoding/json"
	"fmt"
)

type Handler func(ctx context.Context, evt Event) error

type RabbitConsumer struct {
	rm *RabbitMQ
}

func NewRabbitConsumer(rm *RabbitMQ) *RabbitConsumer {
	return &RabbitConsumer{rm: rm}
}

func (c *RabbitConsumer) Run(ctx context.Context, handler Handler, concurrency int) error {
	if concurrency <= 0 {
		concurrency = 1
	}

	// Prefetch limits unacked messages (backpressure)
	if err := c.rm.Channel.Qos(concurrency, 0, false); err != nil {
		return err
	}

	deliveries, err := c.rm.Channel.Consume(
		c.rm.Queue,
		"",
		false, // auto-ack OFF
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return err
	}

	for i := 0; i < concurrency; i++ {
		go func() {
			for d := range deliveries {
				var evt Event
				if err := json.Unmarshal(d.Body, &evt); err != nil {
					_ = d.Reject(false)
					continue
				}
				if evt.TenantID == "" || evt.DocumentID == "" {
					_ = d.Reject(false)
					continue
				}

				if err := handler(ctx, evt); err != nil {
					_ = d.Nack(false, true) // requeue
					continue
				}
				_ = d.Ack(false)
			}
		}()
	}

	<-ctx.Done()
	_ = c.rm.Channel.Cancel("", false)
	return nil
}

func (e Event) String() string {
	return fmt.Sprintf("%s tenant=%s doc=%s v=%d", e.Type, e.TenantID, e.DocumentID, e.Version)
}
