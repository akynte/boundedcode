package kafkax

import (
	"context"
	"encoding/json"
)

// Producer publishes JSON-encoded messages to a topic.
type Producer interface {
	Publish(ctx context.Context, topic string, key string, v any) error
}

// Handler consumes one decoded message.
type Handler func(ctx context.Context, key string, value []byte) error

// Consumer subscribes a handler to a topic.
type Consumer interface {
	Subscribe(ctx context.Context, topic string, group string, h Handler) error
}

// MemProducer is an in-memory Producer used in tests.
type MemProducer struct{ Sent map[string][][]byte }

func NewMemProducer() *MemProducer { return &MemProducer{Sent: map[string][][]byte{}} }

func (m *MemProducer) Publish(_ context.Context, topic, _ string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	m.Sent[topic] = append(m.Sent[topic], b)
	return nil
}
