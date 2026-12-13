package audit

import (
	"context"
	"encoding/json"

	"github.com/acme/events"
	"github.com/acme/kafkax"
)

type Row struct {
	UserID, SessionID, IP string
	At                    int64
}

type Sink interface {
	Insert(ctx context.Context, r Row) error
}

type Auditor struct{ Sink Sink }

func (a *Auditor) Start(ctx context.Context, c kafkax.Consumer) error {
	return c.Subscribe(ctx, events.TopicUserLoggedIn, "audit-service", a.onLoggedIn)
}

func (a *Auditor) onLoggedIn(ctx context.Context, _ string, value []byte) error {
	var ev events.UserLoggedIn
	if err := json.Unmarshal(value, &ev); err != nil {
		return err
	}
	return a.Sink.Insert(ctx, Row{UserID: ev.UserID, SessionID: ev.SessionID, IP: ev.IP, At: ev.At})
}
