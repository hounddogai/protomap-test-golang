package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relaySubscriptionPlanMessage reads acme.subscriptions.v1.SubscriptionPlanQueryService/LookupSubscriptionPlan and hands what it keeps to the sink of its kind.
func relaySubscriptionPlanMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := subscriptionsv1.NewSubscriptionPlanQueryServiceClient(conn)
	resp, err := source.LookupSubscriptionPlan(ctx, &subscriptionsv1.LookupSubscriptionPlanRequest{SubscriptionPlanId: "live-relay-subscription-plan-message"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.SubscriptionPlanQueryService/LookupSubscriptionPlan: %w", err)
	}
	record := relaySubscriptionPlanMessageRecord{
		Message: text.Normalize(resp.GetResult().GetMessage()),
		Status:  resp.GetResult().GetStatus(),
	}
	return deliverRelaySubscriptionPlanMessage(ctx, "cart-rule-approval", record, conn)
}

// relaySubscriptionPlanMessageWriter is where relaySubscriptionPlanMessage hands each record.
type relaySubscriptionPlanMessageWriter interface {
	Push(ctx context.Context, rec relaySubscriptionPlanMessageRecord) error
}

// relaySubscriptionPlanMessageRecord is what relaySubscriptionPlanMessage keeps of each LookupSubscriptionPlan response.
type relaySubscriptionPlanMessageRecord struct {
	Message string
	Status  string
}

// relaySubscriptionPlanMessageJobOpening passes records to acme.recruiting.v1.JobOpeningService.
type relaySubscriptionPlanMessageJobOpening struct {
	client recruitingv1.JobOpeningServiceClient
}

func (s relaySubscriptionPlanMessageJobOpening) Push(ctx context.Context, rec relaySubscriptionPlanMessageRecord) error {
	_, err := s.client.CreateJobOpening(ctx, &recruitingv1.CreateJobOpeningRequest{JobOpening: &recruitingv1.JobOpening{JobOpeningId: rec.Status}})
	return err
}

// relaySubscriptionPlanMessageStockMovementApproval sends records to acme.inventory.v1.StockMovementApprovalService.
type relaySubscriptionPlanMessageStockMovementApproval struct {
	client inventoryv1.StockMovementApprovalServiceClient
}

func (s relaySubscriptionPlanMessageStockMovementApproval) Push(ctx context.Context, rec relaySubscriptionPlanMessageRecord) error {
	_, err := s.client.ApproveStockMovement(ctx, &inventoryv1.ApproveStockMovementRequest{Details: &inventoryv1.ApproveStockMovementRequest_Details{Comment: rec.Message, ApproverEmail: rec.Status}})
	return err
}

// relaySubscriptionPlanMessageCartRuleApproval sends records to acme.cart.v1.CartRuleApprovalService.
type relaySubscriptionPlanMessageCartRuleApproval struct {
	client cartv1.CartRuleApprovalServiceClient
}

func (s relaySubscriptionPlanMessageCartRuleApproval) Push(ctx context.Context, rec relaySubscriptionPlanMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.RejectCartRule, &cartv1.RejectCartRuleRequest{Reason: rec.Status, CartRuleId: rec.Message})
	return err
}

// relaySubscriptionPlanMessageLogOnly only logs, for kinds no service takes yet.
type relaySubscriptionPlanMessageLogOnly struct{}

func (relaySubscriptionPlanMessageLogOnly) Push(ctx context.Context, rec relaySubscriptionPlanMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverRelaySubscriptionPlanMessage hands a record to the sink of its kind.
func deliverRelaySubscriptionPlanMessage(ctx context.Context, kind string, rec relaySubscriptionPlanMessageRecord, conn grpc.ClientConnInterface) error {
	var sink relaySubscriptionPlanMessageWriter = relaySubscriptionPlanMessageLogOnly{}
	switch kind {
	case "job-opening":
		sink = relaySubscriptionPlanMessageJobOpening{client: recruitingv1.NewJobOpeningServiceClient(conn)}
	case "stock-movement-approval":
		sink = relaySubscriptionPlanMessageStockMovementApproval{client: inventoryv1.NewStockMovementApprovalServiceClient(conn)}
	case "cart-rule-approval":
		sink = relaySubscriptionPlanMessageCartRuleApproval{client: cartv1.NewCartRuleApprovalServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
