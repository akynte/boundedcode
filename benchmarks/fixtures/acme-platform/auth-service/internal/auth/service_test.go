package auth

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/acme/auth-service/internal/store"
	"github.com/acme/events"
	"github.com/acme/kafkax"
)

func TestRegisterAndLogin(t *testing.T) {
	p := kafkax.NewMemProducer()
	svc := NewService(store.NewMemStore(), p, StaticIssuer{Token: "tok"})
	ctx := context.Background()
	if _, err := svc.Register(ctx, "a@b.c", "pw"); err != nil {
		t.Fatal(err)
	}
	tok, err := svc.Login(ctx, "a@b.c", "pw", "127.0.0.1")
	if err != nil || tok != "tok" {
		t.Fatalf("login: %v %q", err, tok)
	}
	if _, err := svc.Login(ctx, "a@b.c", "bad", "127.0.0.1"); err != ErrInvalidCredentials {
		t.Fatalf("expected invalid creds, got %v", err)
	}
	var ev events.UserLoggedIn
	if err := json.Unmarshal(p.Sent[events.TopicUserLoggedIn][0], &ev); err != nil {
		t.Fatal(err)
	}
	if ev.SessionID != "tok" {
		t.Fatalf("bad event %+v", ev)
	}
}
