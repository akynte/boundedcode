package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/acme/events"
	"github.com/acme/kafkax"
)

type Mailer interface {
	Send(ctx context.Context, to, subject string) error
}

type Notifier struct{ Mail Mailer }

func (n *Notifier) Start(ctx context.Context, c kafkax.Consumer) error {
	if err := c.Subscribe(ctx, events.TopicUserRegistered, "notification-service", n.onRegistered); err != nil {
		return err
	}
	return c.Subscribe(ctx, events.TopicUserLoggedIn, "notification-service", n.onLoggedIn)
}

func (n *Notifier) onRegistered(ctx context.Context, _ string, value []byte) error {
	var ev events.UserRegistered
	if err := json.Unmarshal(value, &ev); err != nil {
		return fmt.Errorf("decode UserRegistered: %w", err)
	}
	return n.Mail.Send(ctx, ev.Email, "Welcome")
}

func (n *Notifier) onLoggedIn(ctx context.Context, _ string, value []byte) error {
	var ev events.UserLoggedIn
	if err := json.Unmarshal(value, &ev); err != nil {
		return fmt.Errorf("decode UserLoggedIn: %w", err)
	}
	log.Printf("login from %s for user %s", ev.IP, ev.UserID)
	return nil
}
