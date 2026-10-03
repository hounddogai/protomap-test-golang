package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffShiftTitle reads acme.scheduling.v1.ShiftService/UpdateShift and hands what it keeps to the sink of its kind.
func handOffShiftTitle(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := schedulingv1.NewShiftServiceClient(conn)
	found, err := source.UpdateShift(ctx, &schedulingv1.UpdateShiftRequest{})
	if err != nil {
		return fmt.Errorf("acme.scheduling.v1.ShiftService/UpdateShift: %w", err)
	}
	record := handOffShiftTitleRecord{
		Title:   found.GetShift().GetTitle(),
		Message: found.GetResult().GetMessage(),
		ShiftID: found.GetShift().GetShiftId(),
	}
	sinks := map[string]handOffShiftTitleWriter{
		"subscription-plan-workflow": handOffShiftTitleSubscriptionPlanWorkflow{client: subscriptionsv1.NewSubscriptionPlanWorkflowServiceClient(conn)},
		"gift-card-approval":         handOffShiftTitleGiftCardApproval{client: giftcardsv1.NewGiftCardApprovalServiceClient(conn)},
	}
	return routeHandOffShiftTitle(ctx, "subscription-plan-workflow", record, sinks)
}

// handOffShiftTitleWriter is where handOffShiftTitle hands each record.
type handOffShiftTitleWriter interface {
	Forward(ctx context.Context, rec handOffShiftTitleRecord) error
}

// handOffShiftTitleRecord is what handOffShiftTitle keeps of each UpdateShift response.
type handOffShiftTitleRecord struct {
	Title   string
	Message string
	ShiftID string
}

// handOffShiftTitleSubscriptionPlanWorkflow hands records to acme.subscriptions.v1.SubscriptionPlanWorkflowService.
type handOffShiftTitleSubscriptionPlanWorkflow struct {
	client subscriptionsv1.SubscriptionPlanWorkflowServiceClient
}

func (s handOffShiftTitleSubscriptionPlanWorkflow) Forward(ctx context.Context, rec handOffShiftTitleRecord) error {
	_, err := s.client.PauseSubscriptionPlanWorkflow(ctx, &subscriptionsv1.PauseSubscriptionPlanWorkflowRequest{Details: &subscriptionsv1.PauseSubscriptionPlanWorkflowRequest_Details{InitiatedBy: rec.ShiftID}, Reason: rec.Title})
	return err
}

// handOffShiftTitleGiftCardApproval hands records to acme.giftcards.v1.GiftCardApprovalService.
type handOffShiftTitleGiftCardApproval struct {
	client giftcardsv1.GiftCardApprovalServiceClient
}

func (s handOffShiftTitleGiftCardApproval) Forward(ctx context.Context, rec handOffShiftTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListPendingGiftCards, &giftcardsv1.ListPendingGiftCardsRequest{OrderBy: rec.ShiftID})
	return err
}

// routeHandOffShiftTitle hands a record to the sink registered for kind.
func routeHandOffShiftTitle(ctx context.Context, kind string, rec handOffShiftTitleRecord, sinks map[string]handOffShiftTitleWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Forward(ctx, rec)
}
