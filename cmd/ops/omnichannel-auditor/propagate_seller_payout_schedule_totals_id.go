package main

import (
	"context"
	"fmt"

	budgetingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/budgeting/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// propagateSellerPayoutScheduleTotalsID reads acme.sellers.v1.SellerPayoutScheduleReportingService/CountSellerPayoutScheduleTotals and hands what it keeps to the sink of its kind.
func propagateSellerPayoutScheduleTotalsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := sellersv1.NewSellerPayoutScheduleReportingServiceClient(conn)
	resp, err := source.CountSellerPayoutScheduleTotals(ctx, &sellersv1.CountSellerPayoutScheduleTotalsRequest{OrderBy: "primary-propagate-seller-payout-schedule-totals-id"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerPayoutScheduleReportingService/CountSellerPayoutScheduleTotals: %w", err)
	}
	rec := propagateSellerPayoutScheduleTotalsIDRecord{
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
		Status:        text.Normalize(resp.GetResult().GetStatus()),
		Message:       resp.GetResult().GetMessage(),
	}
	sinks := map[string]propagateSellerPayoutScheduleTotalsIDTarget{
		"budget-calculation":     propagateSellerPayoutScheduleTotalsIDBudgetCalculation{client: budgetingv1.NewBudgetCalculationServiceClient(conn)},
		"points-ledger-workflow": propagateSellerPayoutScheduleTotalsIDPointsLedgerWorkflow{client: loyaltyv1.NewPointsLedgerWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "budget-calculation" {
			continue
		}
		if err := sink.Send(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// propagateSellerPayoutScheduleTotalsIDTarget is where propagateSellerPayoutScheduleTotalsID hands each record.
type propagateSellerPayoutScheduleTotalsIDTarget interface {
	Send(ctx context.Context, rec propagateSellerPayoutScheduleTotalsIDRecord) error
}

// propagateSellerPayoutScheduleTotalsIDRecord is what propagateSellerPayoutScheduleTotalsID keeps of each CountSellerPayoutScheduleTotals response.
type propagateSellerPayoutScheduleTotalsIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// propagateSellerPayoutScheduleTotalsIDBudgetCalculation hands records to acme.budgeting.v1.BudgetCalculationService.
type propagateSellerPayoutScheduleTotalsIDBudgetCalculation struct {
	client budgetingv1.BudgetCalculationServiceClient
}

func (s propagateSellerPayoutScheduleTotalsIDBudgetCalculation) Send(ctx context.Context, rec propagateSellerPayoutScheduleTotalsIDRecord) error {
	_, err := s.client.CalculateBudget(ctx, &budgetingv1.CalculateBudgetRequest{Budget: &budgetingv1.Budget{CurrencyCode: rec.Message}})
	return err
}

// propagateSellerPayoutScheduleTotalsIDPointsLedgerWorkflow hands records to acme.loyalty.v1.PointsLedgerWorkflowService.
type propagateSellerPayoutScheduleTotalsIDPointsLedgerWorkflow struct {
	client loyaltyv1.PointsLedgerWorkflowServiceClient
}

func (s propagateSellerPayoutScheduleTotalsIDPointsLedgerWorkflow) Send(ctx context.Context, rec propagateSellerPayoutScheduleTotalsIDRecord) error {
	_, err := s.client.CancelPointsLedgerWorkflow(ctx, &loyaltyv1.CancelPointsLedgerWorkflowRequest{PointsLedger: &loyaltyv1.PointsLedger{CurrencyCode: rec.Message}, Details: &loyaltyv1.CancelPointsLedgerWorkflowRequest_Details{Step: rec.Status}})
	return err
}
