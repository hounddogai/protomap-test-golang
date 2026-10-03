package main

import (
	"context"
	"fmt"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// copyBackorderCalculationMessage reads acme.orders.v1.BackorderCalculationService/ExplainBackorderCalculation and hands what it keeps to the sink of its kind.
func copyBackorderCalculationMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := ordersv1.NewBackorderCalculationServiceClient(conn)
	reply, err := upstream.ExplainBackorderCalculation(ctx, &ordersv1.ExplainBackorderCalculationRequest{BackorderId: "live-copy-backorder-calculation-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.BackorderCalculationService/ExplainBackorderCalculation: %w", err)
	}
	rec := copyBackorderCalculationMessageRecord{
		Message: text.Normalize(reply.GetOutcome().GetMessage()),
		Subject: reply.GetBackorder().GetSubject(),
	}
	return actOnCopyBackorderCalculationMessage(ctx, "shipment-validation", rec, conn)
}

// copyBackorderCalculationMessageDestination is where copyBackorderCalculationMessage hands each record.
type copyBackorderCalculationMessageDestination interface {
	Deliver(ctx context.Context, rec copyBackorderCalculationMessageRecord) error
}

// copyBackorderCalculationMessageRecord is what copyBackorderCalculationMessage keeps of each ExplainBackorderCalculation response.
type copyBackorderCalculationMessageRecord struct {
	Message string
	Subject string
}

// copyBackorderCalculationMessageReviewModerationApproval hands records to acme.reviews.v1.ReviewModerationApprovalService.
type copyBackorderCalculationMessageReviewModerationApproval struct {
	client reviewsv1.ReviewModerationApprovalServiceClient
}

func (s copyBackorderCalculationMessageReviewModerationApproval) Deliver(ctx context.Context, rec copyBackorderCalculationMessageRecord) error {
	_, err := s.client.CommentReviewModerationApproval(ctx, &reviewsv1.CommentReviewModerationApprovalRequest{ReviewModeration: &reviewsv1.ReviewModeration{Subject: rec.Subject}, Details: &reviewsv1.CommentReviewModerationApprovalRequest_Details{Comment: rec.Message}})
	return err
}

// copyBackorderCalculationMessageShipmentValidation hands records to acme.shipping.v1.ShipmentValidationService.
type copyBackorderCalculationMessageShipmentValidation struct {
	client shippingv1.ShipmentValidationServiceClient
}

func (s copyBackorderCalculationMessageShipmentValidation) Deliver(ctx context.Context, rec copyBackorderCalculationMessageRecord) error {
	_, err := s.client.NormalizeShipment(ctx, &shippingv1.NormalizeShipmentRequest{Reason: rec.Message, Details: &shippingv1.NormalizeShipmentRequest_Details{Locale: rec.Subject}})
	return err
}

// actOnCopyBackorderCalculationMessage runs the action registered for kind.
func actOnCopyBackorderCalculationMessage(ctx context.Context, kind string, rec copyBackorderCalculationMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"review-moderation-approval": func(ctx context.Context) error {
			return copyBackorderCalculationMessageReviewModerationApproval{client: reviewsv1.NewReviewModerationApprovalServiceClient(conn)}.Deliver(ctx, rec)
		},
		"shipment-validation": func(ctx context.Context) error {
			return copyBackorderCalculationMessageShipmentValidation{client: shippingv1.NewShipmentValidationServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
