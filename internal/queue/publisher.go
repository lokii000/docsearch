package queue

import (
	"context"
	"encoding/json"
)

type Publisher interface {
	PublishEvent(ctx context.Context, evt Event) error
}

type RabbitPublisher struct {
	rm *RabbitMQ
}

func NewRabbitPublisher(rm *RabbitMQ) *RabbitPublisher {
	return &RabbitPublisher{rm: rm}
}

func (p *RabbitPublisher) PublishEvent(ctx context.Context, evt Event) error {
	b, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return p.rm.Publish(ctx, string(evt.Type), b)
}
