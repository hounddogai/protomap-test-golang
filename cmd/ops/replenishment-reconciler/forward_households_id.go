package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardHouseholdsID reads acme.customers.v1.HouseholdQueryService/ResolveHouseholds and hands what it keeps to the sink of its kind.
func forwardHouseholdsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := customersv1.NewHouseholdQueryServiceClient(conn)
	got, err := source.ResolveHouseholds(ctx, &customersv1.ResolveHouseholdsRequest{})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.HouseholdQueryService/ResolveHouseholds: %w", err)
	}
	record := forwardHouseholdsIDRecord{
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		Status:        got.GetResult().GetStatus(),
	}
	return actOnForwardHouseholdsID(ctx, "reward-lifecycle", record, conn)
}

// forwardHouseholdsIDDestination is where forwardHouseholdsID hands each record.
type forwardHouseholdsIDDestination interface {
	Write(ctx context.Context, rec forwardHouseholdsIDRecord) error
}

// forwardHouseholdsIDRecord is what forwardHouseholdsID keeps of each ResolveHouseholds response.
type forwardHouseholdsIDRecord struct {
	CorrelationID string
	Message       string
	NextPageToken string
	Status        string
}

// forwardHouseholdsIDRewardLifecycle writes records to acme.loyalty.v1.RewardLifecycleService.
type forwardHouseholdsIDRewardLifecycle struct {
	client loyaltyv1.RewardLifecycleServiceClient
}

func (s forwardHouseholdsIDRewardLifecycle) Write(ctx context.Context, rec forwardHouseholdsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetRewardLifecycle, &loyaltyv1.GetRewardLifecycleRequest{RewardId: rec.Status})
	return err
}

// forwardHouseholdsIDPayoutLifecycle writes records to acme.payments.v1.PayoutLifecycleService.
type forwardHouseholdsIDPayoutLifecycle struct {
	client paymentsv1.PayoutLifecycleServiceClient
}

func (s forwardHouseholdsIDPayoutLifecycle) Write(ctx context.Context, rec forwardHouseholdsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SchedulePayoutExpiry, &paymentsv1.SchedulePayoutExpiryRequest{PayoutId: rec.Status, Payout: &paymentsv1.Payout{PayoutId: rec.CorrelationID}})
	return err
}

// forwardHouseholdsIDSynonymExport hands records to acme.search.v1.SynonymExportService.
type forwardHouseholdsIDSynonymExport struct {
	client searchv1.SynonymExportServiceClient
}

func (s forwardHouseholdsIDSynonymExport) Write(ctx context.Context, rec forwardHouseholdsIDRecord) error {
	_, err := s.client.ShareSynonymExport(ctx, &searchv1.ShareSynonymExportRequest{Reason: rec.Message, SynonymId: rec.NextPageToken, Details: &searchv1.ShareSynonymExportRequest_Details{Channel: rec.CorrelationID}})
	return err
}

// forwardHouseholdsIDTrackingEventApproval hands records to acme.shipping.v1.TrackingEventApprovalService.
type forwardHouseholdsIDTrackingEventApproval struct {
	client shippingv1.TrackingEventApprovalServiceClient
}

func (s forwardHouseholdsIDTrackingEventApproval) Write(ctx context.Context, rec forwardHouseholdsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.EscalateTrackingEvent, &shippingv1.EscalateTrackingEventRequest{TrackingEvent: &shippingv1.TrackingEvent{Source: rec.NextPageToken}})
	return err
}

// actOnForwardHouseholdsID runs the action registered for kind.
func actOnForwardHouseholdsID(ctx context.Context, kind string, rec forwardHouseholdsIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"reward-lifecycle": func(ctx context.Context) error {
			return forwardHouseholdsIDRewardLifecycle{client: loyaltyv1.NewRewardLifecycleServiceClient(conn)}.Write(ctx, rec)
		},
		"payout-lifecycle": func(ctx context.Context) error {
			return forwardHouseholdsIDPayoutLifecycle{client: paymentsv1.NewPayoutLifecycleServiceClient(conn)}.Write(ctx, rec)
		},
		"synonym-export": func(ctx context.Context) error {
			return forwardHouseholdsIDSynonymExport{client: searchv1.NewSynonymExportServiceClient(conn)}.Write(ctx, rec)
		},
		"tracking-event-approval": func(ctx context.Context) error {
			return forwardHouseholdsIDTrackingEventApproval{client: shippingv1.NewTrackingEventApprovalServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
