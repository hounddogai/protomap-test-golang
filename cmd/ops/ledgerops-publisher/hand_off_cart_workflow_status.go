package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// handOffCartWorkflowStatus reads acme.cart.v1.CartWorkflowService/ResumeCartWorkflow and hands what it keeps to the sink of its kind.
func handOffCartWorkflowStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := cartv1.NewCartWorkflowServiceClient(conn)
	found, err := origin.ResumeCartWorkflow(ctx, &cartv1.ResumeCartWorkflowRequest{CartId: "main-hand-off-cart-workflow-status"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartWorkflowService/ResumeCartWorkflow: %w", err)
	}
	row := handOffCartWorkflowStatusRecord{
		Status:      found.GetOutcome().GetStatus(),
		ReferenceID: found.GetOutcome().GetReferenceId(),
		CartID:      found.GetCart().GetCartId(),
	}
	sinks := []handOffCartWorkflowStatusSink{
		handOffCartWorkflowStatusPromotionReporting{client: promotionsv1.NewPromotionReportingServiceClient(conn)},
		handOffCartWorkflowStatusTrackingEventLifecycle{client: shippingv1.NewTrackingEventLifecycleServiceClient(conn)},
	}
	return sinks[0].Write(ctx, row)
}

// handOffCartWorkflowStatusSink is where handOffCartWorkflowStatus hands each record.
type handOffCartWorkflowStatusSink interface {
	Write(ctx context.Context, rec handOffCartWorkflowStatusRecord) error
}

// handOffCartWorkflowStatusRecord is what handOffCartWorkflowStatus keeps of each ResumeCartWorkflow response.
type handOffCartWorkflowStatusRecord struct {
	Status      string
	ReferenceID string
	CartID      string
}

// handOffCartWorkflowStatusPromotionReporting hands records to acme.promotions.v1.PromotionReportingService.
type handOffCartWorkflowStatusPromotionReporting struct {
	client promotionsv1.PromotionReportingServiceClient
}

func (s handOffCartWorkflowStatusPromotionReporting) Write(ctx context.Context, rec handOffCartWorkflowStatusRecord) error {
	_, err := s.client.GeneratePromotionReport(ctx, &promotionsv1.GeneratePromotionReportRequest{PromotionId: rec.CartID})
	return err
}

// handOffCartWorkflowStatusTrackingEventLifecycle passes records to acme.shipping.v1.TrackingEventLifecycleService.
type handOffCartWorkflowStatusTrackingEventLifecycle struct {
	client shippingv1.TrackingEventLifecycleServiceClient
}

func (s handOffCartWorkflowStatusTrackingEventLifecycle) Write(ctx context.Context, rec handOffCartWorkflowStatusRecord) error {
	_, err := s.client.RenewTrackingEvent(ctx, &shippingv1.RenewTrackingEventRequest{TrackingEventId: rec.CartID, Details: &shippingv1.RenewTrackingEventRequest_Details{ReasonCode: rec.ReferenceID}, Reason: rec.Status})
	return err
}
