package main

import (
	"context"
	"fmt"
	"os"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayPartnerWebhookMessage reads acme.partnerapi.v1.PartnerWebhookQueryService/LookupPartnerWebhook and hands what it keeps to the sink of its kind.
func replayPartnerWebhookMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := partnerapiv1.NewPartnerWebhookQueryServiceClient(conn)
	resp, err := source.LookupPartnerWebhook(ctx, &partnerapiv1.LookupPartnerWebhookRequest{PartnerWebhookId: "live-replay-partner-webhook-message"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerWebhookQueryService/LookupPartnerWebhook: %w", err)
	}
	entry := replayPartnerWebhookMessageRecord{
		Message: text.Normalize(resp.GetResult().GetMessage()),
		Status:  resp.GetResult().GetStatus(),
	}
	sinks := map[string]replayPartnerWebhookMessageWriter{
		"preference-lifecycle": replayPartnerWebhookMessagePreferenceLifecycle{client: customersv1.NewPreferenceLifecycleServiceClient(conn)},
		"payout-validation":    replayPartnerWebhookMessagePayoutValidation{client: paymentsv1.NewPayoutValidationServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("REPLAY_PARTNER_WEBHOOK_MESSAGE_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, entry)
}

// replayPartnerWebhookMessageWriter is where replayPartnerWebhookMessage hands each record.
type replayPartnerWebhookMessageWriter interface {
	Write(ctx context.Context, rec replayPartnerWebhookMessageRecord) error
}

// replayPartnerWebhookMessageRecord is what replayPartnerWebhookMessage keeps of each LookupPartnerWebhook response.
type replayPartnerWebhookMessageRecord struct {
	Message string
	Status  string
}

// replayPartnerWebhookMessagePreferenceLifecycle sends records to acme.customers.v1.PreferenceLifecycleService.
type replayPartnerWebhookMessagePreferenceLifecycle struct {
	client customersv1.PreferenceLifecycleServiceClient
}

func (s replayPartnerWebhookMessagePreferenceLifecycle) Write(ctx context.Context, rec replayPartnerWebhookMessageRecord) error {
	_, err := s.client.ExpirePreference(ctx, &customersv1.ExpirePreferenceRequest{PreferenceId: rec.Message})
	return err
}

// replayPartnerWebhookMessagePayoutValidation sends records to acme.payments.v1.PayoutValidationService.
type replayPartnerWebhookMessagePayoutValidation struct {
	client paymentsv1.PayoutValidationServiceClient
}

func (s replayPartnerWebhookMessagePayoutValidation) Write(ctx context.Context, rec replayPartnerWebhookMessageRecord) error {
	_, err := s.client.NormalizePayout(ctx, &paymentsv1.NormalizePayoutRequest{PayoutId: rec.Status, Payout: &paymentsv1.Payout{PayoutId: rec.Message}})
	return err
}
