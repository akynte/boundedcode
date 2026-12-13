package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

// HMACIssuer is the default TokenIssuer.
type HMACIssuer struct {
	Secret []byte
	TTL    time.Duration
}

func (h HMACIssuer) Issue(_ context.Context, userID string) (string, error) {
	exp := time.Now().Add(h.TTL).Unix()
	payload := fmt.Sprintf("%s:%d", userID, exp)
	mac := hmac.New(sha256.New, h.Secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// StaticIssuer returns a fixed token; used in tests.
type StaticIssuer struct{ Token string }

func (s StaticIssuer) Issue(context.Context, string) (string, error) { return s.Token, nil }
