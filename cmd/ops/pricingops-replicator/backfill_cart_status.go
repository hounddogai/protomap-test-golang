package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillCartStatus reads acme.cart.v1.CartValidationService/NormalizeCart and hands what it keeps to the sink of its kind.
func backfillCartStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := cartv1.NewCartValidationServiceClient(conn)
	got, err := origin.NormalizeCart(ctx, &cartv1.NormalizeCartRequest{Reason: "default-backfill-cart-status"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartValidationService/NormalizeCart: %w", err)
	}
	row := backfillCartStatusRecord{
		Status:        text.Normalize(got.GetOutcome().GetStatus()),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		ResultStatus:  got.GetResult().GetStatus(),
	}
	sinks := map[string]backfillCartStatusSink{
		"payment-calculation":        backfillCartStatusPaymentCalculation{client: paymentsv1.NewPaymentCalculationServiceClient(conn)},
		"session-query":              backfillCartStatusSessionQuery{client: identityv1.NewSessionQueryServiceClient(conn)},
		"subscription-plan-workflow": backfillCartStatusSubscriptionPlanWorkflow{client: subscriptionsv1.NewSubscriptionPlanWorkflowServiceClient(conn)},
		"category-lifecycle":         backfillCartStatusCategoryLifecycle{client: catalogv1.NewCategoryLifecycleServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "category-lifecycle" {
			continue
		}
		if err := sink.Push(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// backfillCartStatusSink is where backfillCartStatus hands each record.
type backfillCartStatusSink interface {
	Push(ctx context.Context, rec backfillCartStatusRecord) error
}

// backfillCartStatusRecord is what backfillCartStatus keeps of each NormalizeCart response.
type backfillCartStatusRecord struct {
	Status        string
	CorrelationID string
	ResultStatus  string
}

// backfillCartStatusPaymentCalculation passes records to acme.payments.v1.PaymentCalculationService.
type backfillCartStatusPaymentCalculation struct {
	client paymentsv1.PaymentCalculationServiceClient
}

func (s backfillCartStatusPaymentCalculation) Push(ctx context.Context, rec backfillCartStatusRecord) error {
	_, err := s.client.SimulatePayment(ctx, &paymentsv1.SimulatePaymentRequest{Payment: &paymentsv1.Payment{PaymentId: rec.Status}, PaymentId: rec.ResultStatus, Details: &paymentsv1.SimulatePaymentRequest_Details{CurrencyCode: rec.CorrelationID}})
	return err
}

// backfillCartStatusSessionQuery passes records to acme.identity.v1.SessionQueryService.
type backfillCartStatusSessionQuery struct {
	client identityv1.SessionQueryServiceClient
}

func (s backfillCartStatusSessionQuery) Push(ctx context.Context, rec backfillCartStatusRecord) error {
	_, err := s.client.SummarizeSessions(ctx, &identityv1.SummarizeSessionsRequest{Reason: rec.CorrelationID, SessionId: rec.Status})
	return err
}

// backfillCartStatusSubscriptionPlanWorkflow hands records to acme.subscriptions.v1.SubscriptionPlanWorkflowService.
type backfillCartStatusSubscriptionPlanWorkflow struct {
	client subscriptionsv1.SubscriptionPlanWorkflowServiceClient
}

func (s backfillCartStatusSubscriptionPlanWorkflow) Push(ctx context.Context, rec backfillCartStatusRecord) error {
	_, err := s.client.StartSubscriptionPlanWorkflow(ctx, &subscriptionsv1.StartSubscriptionPlanWorkflowRequest{Details: &subscriptionsv1.StartSubscriptionPlanWorkflowRequest_Details{Step: rec.Status}})
	return err
}

// backfillCartStatusCategoryLifecycle writes records to acme.catalog.v1.CategoryLifecycleService.
type backfillCartStatusCategoryLifecycle struct {
	client catalogv1.CategoryLifecycleServiceClient
}

func (s backfillCartStatusCategoryLifecycle) Push(ctx context.Context, rec backfillCartStatusRecord) error {
	_, err := s.client.ActivateCategory(ctx, &catalogv1.ActivateCategoryRequest{Details: &catalogv1.ActivateCategoryRequest_Details{ReasonCode: rec.Status}, CategoryId: rec.CorrelationID})
	return err
}
