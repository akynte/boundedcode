package consumer

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/acme/events"
)

type fakeMailer struct{ sent []string }

func (f *fakeMailer) Send(_ context.Context, to, _ string) error {
	f.sent = append(f.sent, to)
	return nil
}

func TestOnRegistered(t *testing.T) {
	fm := &fakeMailer{}
	n := &Notifier{Mail: fm}
	b, _ := json.Marshal(events.UserRegistered{UserID: "u1", Email: "x@y.z", CreatedAt: 1})
	if err := n.onRegistered(context.Background(), "u1", b); err != nil {
		t.Fatal(err)
	}
	if len(fm.sent) != 1 || fm.sent[0] != "x@y.z" {
		t.Fatalf("unexpected %v", fm.sent)
	}
}
