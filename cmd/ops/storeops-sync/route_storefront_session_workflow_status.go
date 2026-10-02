package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"google.golang.org/grpc"
)

// routeStorefrontSessionWorkflowStatus reads acme.storefront.v1.StorefrontSessionWorkflowService/SignalStorefrontSessionWorkflow and hands what it keeps to the sink of its kind.
func routeStorefrontSessionWorkflowStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := storefrontv1.NewStorefrontSessionWorkflowServiceClient(conn)
	found, err := reader.SignalStorefrontSessionWorkflow(ctx, &storefrontv1.SignalStorefrontSessionWorkflowRequest{Reason: "nightly-route-storefront-session-workflow-status"})
	if err != nil {
		return fmt.Errorf("acme.storefront.v1.StorefrontSessionWorkflowService/SignalStorefrontSessionWorkflow: %w", err)
	}
	record := routeStorefrontSessionWorkflowStatusRecord{
		Status:        found.GetOutcome().GetStatus(),
		ReferenceID:   found.GetOutcome().GetReferenceId(),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	sinks := []routeStorefrontSessionWorkflowStatusTarget{
		routeStorefrontSessionWorkflowStatusPaymentLifecycle{client: paymentsv1.NewPaymentLifecycleServiceClient(conn)},
		routeStorefrontSessionWorkflowStatusUserValidation{client: identityv1.NewUserValidationServiceClient(conn)},
	}
	return sinks[1].Push(ctx, record)
}

// routeStorefrontSessionWorkflowStatusTarget is where routeStorefrontSessionWorkflowStatus hands each record.
type routeStorefrontSessionWorkflowStatusTarget interface {
	Push(ctx context.Context, rec routeStorefrontSessionWorkflowStatusRecord) error
}

// routeStorefrontSessionWorkflowStatusRecord is what routeStorefrontSessionWorkflowStatus keeps of each SignalStorefrontSessionWorkflow response.
type routeStorefrontSessionWorkflowStatusRecord struct {
	Status        string
	ReferenceID   string
	CorrelationID string
}

// routeStorefrontSessionWorkflowStatusPaymentLifecycle hands records to acme.payments.v1.PaymentLifecycleService.
type routeStorefrontSessionWorkflowStatusPaymentLifecycle struct {
	client paymentsv1.PaymentLifecycleServiceClient
}

func (s routeStorefrontSessionWorkflowStatusPaymentLifecycle) Push(ctx context.Context, rec routeStorefrontSessionWorkflowStatusRecord) error {
	_, err := s.client.SchedulePaymentExpiry(ctx, &paymentsv1.SchedulePaymentExpiryRequest{PaymentId: rec.CorrelationID, Payment: &paymentsv1.Payment{Notes: rec.Status, PaymentId: rec.ReferenceID}})
	return err
}

// routeStorefrontSessionWorkflowStatusUserValidation writes records to acme.identity.v1.UserValidationService.
type routeStorefrontSessionWorkflowStatusUserValidation struct {
	client identityv1.UserValidationServiceClient
}

func (s routeStorefrontSessionWorkflowStatusUserValidation) Push(ctx context.Context, rec routeStorefrontSessionWorkflowStatusRecord) error {
	_, err := s.client.NormalizeUser(ctx, &identityv1.NormalizeUserRequest{Reason: rec.Status})
	return err
}
