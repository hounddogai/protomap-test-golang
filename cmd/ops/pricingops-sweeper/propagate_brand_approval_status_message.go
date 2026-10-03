package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// propagateBrandApprovalStatusMessage reads acme.catalog.v1.BrandApprovalService/GetBrandApprovalStatus and hands what it keeps to the sink of its kind.
func propagateBrandApprovalStatusMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := catalogv1.NewBrandApprovalServiceClient(conn)
	reply, err := upstream.GetBrandApprovalStatus(ctx, &catalogv1.GetBrandApprovalStatusRequest{BrandId: "default-propagate-brand-approval-status-message"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.BrandApprovalService/GetBrandApprovalStatus: %w", err)
	}
	record := propagateBrandApprovalStatusMessageRecord{
		Message:       reply.GetResult().GetMessage(),
		CorrelationID: reply.GetResult().GetCorrelationId(),
		BrandID:       reply.GetBrand().GetBrandId(),
	}
	return actOnPropagateBrandApprovalStatusMessage(ctx, "payment-lifecycle", record, conn)
}

// propagateBrandApprovalStatusMessageDestination is where propagateBrandApprovalStatusMessage hands each record.
type propagateBrandApprovalStatusMessageDestination interface {
	Push(ctx context.Context, rec propagateBrandApprovalStatusMessageRecord) error
}

// propagateBrandApprovalStatusMessageRecord is what propagateBrandApprovalStatusMessage keeps of each GetBrandApprovalStatus response.
type propagateBrandApprovalStatusMessageRecord struct {
	Message       string
	CorrelationID string
	BrandID       string
}

// propagateBrandApprovalStatusMessagePaymentLifecycle writes records to acme.payments.v1.PaymentLifecycleService.
type propagateBrandApprovalStatusMessagePaymentLifecycle struct {
	client paymentsv1.PaymentLifecycleServiceClient
}

func (s propagateBrandApprovalStatusMessagePaymentLifecycle) Push(ctx context.Context, rec propagateBrandApprovalStatusMessageRecord) error {
	_, err := s.client.SuspendPayment(ctx, &paymentsv1.SuspendPaymentRequest{PaymentId: rec.CorrelationID, Details: &paymentsv1.SuspendPaymentRequest_Details{ReasonCode: rec.BrandID}})
	return err
}

// propagateBrandApprovalStatusMessageTrackingEventApproval sends records to acme.shipping.v1.TrackingEventApprovalService.
type propagateBrandApprovalStatusMessageTrackingEventApproval struct {
	client shippingv1.TrackingEventApprovalServiceClient
}

func (s propagateBrandApprovalStatusMessageTrackingEventApproval) Push(ctx context.Context, rec propagateBrandApprovalStatusMessageRecord) error {
	_, err := s.client.ApproveTrackingEvent(ctx, &shippingv1.ApproveTrackingEventRequest{TrackingEventId: rec.CorrelationID})
	return err
}

// actOnPropagateBrandApprovalStatusMessage runs the action registered for kind.
func actOnPropagateBrandApprovalStatusMessage(ctx context.Context, kind string, rec propagateBrandApprovalStatusMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"payment-lifecycle": func(ctx context.Context) error {
			return propagateBrandApprovalStatusMessagePaymentLifecycle{client: paymentsv1.NewPaymentLifecycleServiceClient(conn)}.Push(ctx, rec)
		},
		"tracking-event-approval": func(ctx context.Context) error {
			return propagateBrandApprovalStatusMessageTrackingEventApproval{client: shippingv1.NewTrackingEventApprovalServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
