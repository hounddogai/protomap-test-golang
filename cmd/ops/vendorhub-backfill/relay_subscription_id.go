package main

import (
	"context"
	"fmt"
	"log/slog"

	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"google.golang.org/grpc"
)

// relaySubscriptionID reads acme.subscriptions.v1.SubscriptionApprovalService/ApproveSubscription and hands what it keeps to the sink of its kind.
func relaySubscriptionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := subscriptionsv1.NewSubscriptionApprovalServiceClient(conn)
	got, err := origin.ApproveSubscription(ctx, &subscriptionsv1.ApproveSubscriptionRequest{Reason: "current-relay-subscription-id"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.SubscriptionApprovalService/ApproveSubscription: %w", err)
	}
	record := relaySubscriptionIDRecord{
		SubscriptionID: got.GetSubscription().GetSubscriptionId(),
		Message:        got.GetResult().GetMessage(),
		Status:         got.GetOutcome().GetStatus(),
		CurrencyCode:   got.GetSubscription().GetCurrencyCode(),
	}
	return dispatchRelaySubscriptionID(ctx, "subscription-plan-query", record, conn)
}

// relaySubscriptionIDSink is where relaySubscriptionID hands each record.
type relaySubscriptionIDSink interface {
	Forward(ctx context.Context, rec relaySubscriptionIDRecord) error
}

// relaySubscriptionIDRecord is what relaySubscriptionID keeps of each ApproveSubscription response.
type relaySubscriptionIDRecord struct {
	SubscriptionID string
	Message        string
	Status         string
	CurrencyCode   string
}

// relaySubscriptionIDRedemptionImport writes records to acme.promotions.v1.RedemptionImportService.
type relaySubscriptionIDRedemptionImport struct {
	client promotionsv1.RedemptionImportServiceClient
}

func (s relaySubscriptionIDRedemptionImport) Forward(ctx context.Context, rec relaySubscriptionIDRecord) error {
	_, err := s.client.ValidateRedemptionImport(ctx, &promotionsv1.ValidateRedemptionImportRequest{Redemption: &promotionsv1.Redemption{CorrelationId: rec.CurrencyCode, Kind: rec.Status, RedemptionId: rec.SubscriptionID}})
	return err
}

// relaySubscriptionIDSubscriptionPlanQuery passes records to acme.subscriptions.v1.SubscriptionPlanQueryService.
type relaySubscriptionIDSubscriptionPlanQuery struct {
	client subscriptionsv1.SubscriptionPlanQueryServiceClient
}

func (s relaySubscriptionIDSubscriptionPlanQuery) Forward(ctx context.Context, rec relaySubscriptionIDRecord) error {
	_, err := s.client.FindSubscriptionPlans(ctx, &subscriptionsv1.FindSubscriptionPlansRequest{Filter: &subscriptionsv1.FindSubscriptionPlansRequest_Filter{Query: rec.Message}})
	return err
}

// relaySubscriptionIDParcelLifecycle hands records to acme.shipping.v1.ParcelLifecycleService.
type relaySubscriptionIDParcelLifecycle struct {
	client shippingv1.ParcelLifecycleServiceClient
}

func (s relaySubscriptionIDParcelLifecycle) Forward(ctx context.Context, rec relaySubscriptionIDRecord) error {
	_, err := s.client.TerminateParcel(ctx, &shippingv1.TerminateParcelRequest{Reason: rec.Message})
	return err
}

// relaySubscriptionIDLogOnly only logs, for kinds no service takes yet.
type relaySubscriptionIDLogOnly struct{}

func (relaySubscriptionIDLogOnly) Forward(ctx context.Context, rec relaySubscriptionIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "subscriptionid", rec.SubscriptionID)
	return nil
}

// dispatchRelaySubscriptionID picks the writer of a kind and runs it.
func dispatchRelaySubscriptionID(ctx context.Context, kind string, rec relaySubscriptionIDRecord, conn grpc.ClientConnInterface) error {
	write := relaySubscriptionIDLogOnly{}.Forward
	switch kind {
	case "redemption-import":
		write = relaySubscriptionIDRedemptionImport{client: promotionsv1.NewRedemptionImportServiceClient(conn)}.Forward
	case "subscription-plan-query":
		write = relaySubscriptionIDSubscriptionPlanQuery{client: subscriptionsv1.NewSubscriptionPlanQueryServiceClient(conn)}.Forward
	case "parcel-lifecycle":
		write = relaySubscriptionIDParcelLifecycle{client: shippingv1.NewParcelLifecycleServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
