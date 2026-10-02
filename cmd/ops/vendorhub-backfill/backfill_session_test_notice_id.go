package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"google.golang.org/grpc"
)

// backfillSessionTestNoticeID reads acme.identity.v1.SessionNotificationService/SendSessionTestNotice and hands what it keeps to the sink of its kind.
func backfillSessionTestNoticeID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := identityv1.NewSessionNotificationServiceClient(conn)
	reply, err := reader.SendSessionTestNotice(ctx, &identityv1.SendSessionTestNoticeRequest{Reason: "primary-backfill-session-test-notice-id"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.SessionNotificationService/SendSessionTestNotice: %w", err)
	}
	row := backfillSessionTestNoticeIDRecord{
		SessionID:     reply.GetSession().GetSessionId(),
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Message:       reply.GetResult().GetMessage(),
		Status:        reply.GetResult().GetStatus(),
	}
	sinks := map[string]backfillSessionTestNoticeIDTarget{
		"pick-list-workflow":       backfillSessionTestNoticeIDPickListWorkflow{client: warehousingv1.NewPickListWorkflowServiceClient(conn)},
		"payment":                  backfillSessionTestNoticeIDPayment{client: paymentsv1.NewPaymentServiceClient(conn)},
		"price-override-lifecycle": backfillSessionTestNoticeIDPriceOverrideLifecycle{client: pricingv1.NewPriceOverrideLifecycleServiceClient(conn)},
	}
	return routeBackfillSessionTestNoticeID(ctx, "payment", row, sinks)
}

// backfillSessionTestNoticeIDTarget is where backfillSessionTestNoticeID hands each record.
type backfillSessionTestNoticeIDTarget interface {
	Push(ctx context.Context, rec backfillSessionTestNoticeIDRecord) error
}

// backfillSessionTestNoticeIDRecord is what backfillSessionTestNoticeID keeps of each SendSessionTestNotice response.
type backfillSessionTestNoticeIDRecord struct {
	SessionID     string
	CorrelationID string
	Message       string
	Status        string
}

// backfillSessionTestNoticeIDPickListWorkflow writes records to acme.warehousing.v1.PickListWorkflowService.
type backfillSessionTestNoticeIDPickListWorkflow struct {
	client warehousingv1.PickListWorkflowServiceClient
}

func (s backfillSessionTestNoticeIDPickListWorkflow) Push(ctx context.Context, rec backfillSessionTestNoticeIDRecord) error {
	_, err := s.client.StartPickListWorkflow(ctx, &warehousingv1.StartPickListWorkflowRequest{Reason: rec.SessionID, PickList: &warehousingv1.PickList{Notes: rec.Status}, Details: &warehousingv1.StartPickListWorkflowRequest_Details{Step: rec.Message}})
	return err
}

// backfillSessionTestNoticeIDPayment writes records to acme.payments.v1.PaymentService.
type backfillSessionTestNoticeIDPayment struct {
	client paymentsv1.PaymentServiceClient
}

func (s backfillSessionTestNoticeIDPayment) Push(ctx context.Context, rec backfillSessionTestNoticeIDRecord) error {
	_, err := s.client.SearchPayments(ctx, &paymentsv1.SearchPaymentsRequest{OrderBy: rec.CorrelationID})
	return err
}

// backfillSessionTestNoticeIDPriceOverrideLifecycle writes records to acme.pricing.v1.PriceOverrideLifecycleService.
type backfillSessionTestNoticeIDPriceOverrideLifecycle struct {
	client pricingv1.PriceOverrideLifecycleServiceClient
}

func (s backfillSessionTestNoticeIDPriceOverrideLifecycle) Push(ctx context.Context, rec backfillSessionTestNoticeIDRecord) error {
	_, err := s.client.GetPriceOverrideLifecycle(ctx, &pricingv1.GetPriceOverrideLifecycleRequest{PriceOverrideId: rec.Status})
	return err
}

// routeBackfillSessionTestNoticeID hands a record to the sink registered for kind.
func routeBackfillSessionTestNoticeID(ctx context.Context, kind string, rec backfillSessionTestNoticeIDRecord, sinks map[string]backfillSessionTestNoticeIDTarget) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Push(ctx, rec)
}
