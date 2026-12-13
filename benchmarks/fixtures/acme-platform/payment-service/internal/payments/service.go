package payments

import (
	"context"

	"github.com/acme/events"
	"github.com/acme/kafkax"
)

type Service struct{ Producer kafkax.Producer }

func (s *Service) Create(ctx context.Context, userID string, cents int64) error {
	return s.Producer.Publish(ctx, events.TopicPaymentCreated, userID, events.PaymentCreated{PaymentID: "p1", UserID: userID, AmountCents: cents, Currency: "USD"})
}
