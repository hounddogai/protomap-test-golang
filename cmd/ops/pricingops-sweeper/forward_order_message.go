package main

import (
	"context"
	"fmt"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// forwardOrderMessage reads acme.orders.v1.OrderLifecycleService/TerminateOrder and hands what it keeps to acme.payments.v1.DisputeCalculationService.
func forwardOrderMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := ordersv1.NewOrderLifecycleServiceClient(conn)
	got, err := reader.TerminateOrder(ctx, &ordersv1.TerminateOrderRequest{Reason: "current-forward-order-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderLifecycleService/TerminateOrder: %w", err)
	}
	row := forwardOrderMessageRecord{
		Message:       text.Normalize(got.GetResult().GetMessage()),
		Notes:         got.GetOrder().GetNotes(),
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetOutcome().GetStatus(),
	}
	return forwardOrderMessageDisputeCalculation{client: paymentsv1.NewDisputeCalculationServiceClient(conn)}.Send(ctx, row)
}

// forwardOrderMessageRecord is what forwardOrderMessage keeps of each TerminateOrder response.
type forwardOrderMessageRecord struct {
	Message       string
	Notes         string
	CorrelationID string
	Status        string
}

// forwardOrderMessageDisputeCalculation passes records to acme.payments.v1.DisputeCalculationService.
type forwardOrderMessageDisputeCalculation struct {
	client paymentsv1.DisputeCalculationServiceClient
}

func (s forwardOrderMessageDisputeCalculation) Send(ctx context.Context, rec forwardOrderMessageRecord) error {
	_, err := s.client.CalculateDispute(ctx, &paymentsv1.CalculateDisputeRequest{Dispute: &paymentsv1.Dispute{DisputeId: rec.Status, Subject: rec.Notes}, Details: &paymentsv1.CalculateDisputeRequest_Details{CurrencyCode: rec.Message}})
	return err
}
