package main

import (
	"context"
	"fmt"
	"log/slog"

	careplansv1 "github.com/hounddogai/protomap-test-golang/gen/acme/careplans/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardFulfillmentWorkflowMessage reads acme.fulfillment.v1.FulfillmentWorkflowService/CancelFulfillmentWorkflow and hands what it keeps to the sink of its kind.
func forwardFulfillmentWorkflowMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := fulfillmentv1.NewFulfillmentWorkflowServiceClient(conn)
	resp, err := origin.CancelFulfillmentWorkflow(ctx, &fulfillmentv1.CancelFulfillmentWorkflowRequest{Reason: "default-forward-fulfillment-workflow-message"})
	if err != nil {
		return fmt.Errorf("acme.fulfillment.v1.FulfillmentWorkflowService/CancelFulfillmentWorkflow: %w", err)
	}
	entry := forwardFulfillmentWorkflowMessageRecord{
		Message:        text.Normalize(resp.GetResult().GetMessage()),
		Notes:          resp.GetFulfillment().GetNotes(),
		Status:         resp.GetOutcome().GetStatus(),
		OutcomeMessage: resp.GetOutcome().GetMessage(),
	}
	return dispatchForwardFulfillmentWorkflowMessage(ctx, "care-plan-query", entry, conn)
}

// forwardFulfillmentWorkflowMessageTarget is where forwardFulfillmentWorkflowMessage hands each record.
type forwardFulfillmentWorkflowMessageTarget interface {
	Deliver(ctx context.Context, rec forwardFulfillmentWorkflowMessageRecord) error
}

// forwardFulfillmentWorkflowMessageRecord is what forwardFulfillmentWorkflowMessage keeps of each CancelFulfillmentWorkflow response.
type forwardFulfillmentWorkflowMessageRecord struct {
	Message        string
	Notes          string
	Status         string
	OutcomeMessage string
}

// forwardFulfillmentWorkflowMessageCarrierRateLifecycle hands records to acme.shipping.v1.CarrierRateLifecycleService.
type forwardFulfillmentWorkflowMessageCarrierRateLifecycle struct {
	client shippingv1.CarrierRateLifecycleServiceClient
}

func (s forwardFulfillmentWorkflowMessageCarrierRateLifecycle) Deliver(ctx context.Context, rec forwardFulfillmentWorkflowMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReinstateCarrierRate, &shippingv1.ReinstateCarrierRateRequest{Reason: rec.OutcomeMessage})
	return err
}

// forwardFulfillmentWorkflowMessageLoyaltyMemberApproval writes records to acme.loyalty.v1.LoyaltyMemberApprovalService.
type forwardFulfillmentWorkflowMessageLoyaltyMemberApproval struct {
	client loyaltyv1.LoyaltyMemberApprovalServiceClient
}

func (s forwardFulfillmentWorkflowMessageLoyaltyMemberApproval) Deliver(ctx context.Context, rec forwardFulfillmentWorkflowMessageRecord) error {
	_, err := s.client.GetLoyaltyMemberApprovalStatus(ctx, &loyaltyv1.GetLoyaltyMemberApprovalStatusRequest{LoyaltyMemberId: rec.Notes})
	return err
}

// forwardFulfillmentWorkflowMessageCarePlanQuery hands records to acme.careplans.v1.CarePlanQueryService.
type forwardFulfillmentWorkflowMessageCarePlanQuery struct {
	client careplansv1.CarePlanQueryServiceClient
}

func (s forwardFulfillmentWorkflowMessageCarePlanQuery) Deliver(ctx context.Context, rec forwardFulfillmentWorkflowMessageRecord) error {
	_, err := s.client.PeekCarePlan(ctx, &careplansv1.PeekCarePlanRequest{CarePlanId: rec.OutcomeMessage})
	return err
}

// forwardFulfillmentWorkflowMessageManifestLifecycle writes records to acme.shipping.v1.ManifestLifecycleService.
type forwardFulfillmentWorkflowMessageManifestLifecycle struct {
	client shippingv1.ManifestLifecycleServiceClient
}

func (s forwardFulfillmentWorkflowMessageManifestLifecycle) Deliver(ctx context.Context, rec forwardFulfillmentWorkflowMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ScheduleManifestExpiry, &shippingv1.ScheduleManifestExpiryRequest{Manifest: &shippingv1.Manifest{Notes: rec.Message}, Details: &shippingv1.ScheduleManifestExpiryRequest_Details{InitiatedBy: rec.OutcomeMessage}})
	return err
}

// forwardFulfillmentWorkflowMessageLogOnly only logs, for kinds no service takes yet.
type forwardFulfillmentWorkflowMessageLogOnly struct{}

func (forwardFulfillmentWorkflowMessageLogOnly) Deliver(ctx context.Context, rec forwardFulfillmentWorkflowMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchForwardFulfillmentWorkflowMessage picks the writer of a kind and runs it.
func dispatchForwardFulfillmentWorkflowMessage(ctx context.Context, kind string, rec forwardFulfillmentWorkflowMessageRecord, conn grpc.ClientConnInterface) error {
	write := forwardFulfillmentWorkflowMessageLogOnly{}.Deliver
	switch kind {
	case "carrier-rate-lifecycle":
		write = forwardFulfillmentWorkflowMessageCarrierRateLifecycle{client: shippingv1.NewCarrierRateLifecycleServiceClient(conn)}.Deliver
	case "loyalty-member-approval":
		write = forwardFulfillmentWorkflowMessageLoyaltyMemberApproval{client: loyaltyv1.NewLoyaltyMemberApprovalServiceClient(conn)}.Deliver
	case "care-plan-query":
		write = forwardFulfillmentWorkflowMessageCarePlanQuery{client: careplansv1.NewCarePlanQueryServiceClient(conn)}.Deliver
	case "manifest-lifecycle":
		write = forwardFulfillmentWorkflowMessageManifestLifecycle{client: shippingv1.NewManifestLifecycleServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
