package main

import (
	"context"
	"fmt"

	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"google.golang.org/grpc"
)

// propagateDisputeMessage reads acme.payments.v1.DisputeLifecycleService/ReinstateDispute and hands what it keeps to acme.inventory.v1.ReplenishmentPlanValidationService.
func propagateDisputeMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := paymentsv1.NewDisputeLifecycleServiceClient(conn)
	reply, err := reader.ReinstateDispute(ctx, &paymentsv1.ReinstateDisputeRequest{DisputeId: "primary-propagate-dispute-message"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.DisputeLifecycleService/ReinstateDispute: %w", err)
	}
	record := propagateDisputeMessageRecord{
		Message:     reply.GetOutcome().GetMessage(),
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Subject:     reply.GetDispute().GetSubject(),
	}
	return propagateDisputeMessageReplenishmentPlanValidation{client: inventoryv1.NewReplenishmentPlanValidationServiceClient(conn)}.Send(ctx, record)
}

// propagateDisputeMessageRecord is what propagateDisputeMessage keeps of each ReinstateDispute response.
type propagateDisputeMessageRecord struct {
	Message     string
	ReferenceID string
	Subject     string
}

// propagateDisputeMessageReplenishmentPlanValidation passes records to acme.inventory.v1.ReplenishmentPlanValidationService.
type propagateDisputeMessageReplenishmentPlanValidation struct {
	client inventoryv1.ReplenishmentPlanValidationServiceClient
}

func (s propagateDisputeMessageReplenishmentPlanValidation) Send(ctx context.Context, rec propagateDisputeMessageRecord) error {
	_, err := s.client.NormalizeReplenishmentPlan(ctx, &inventoryv1.NormalizeReplenishmentPlanRequest{ReplenishmentPlanId: rec.Subject, ReplenishmentPlan: &inventoryv1.ReplenishmentPlan{Number: rec.ReferenceID}})
	return err
}
