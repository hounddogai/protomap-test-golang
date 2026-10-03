package main

import (
	"context"
	"fmt"

	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	expensesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/expenses/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	"google.golang.org/grpc"
)

// forwardTierName reads acme.loyalty.v1.TierLifecycleService/SuspendTier and hands what it keeps to the sink of its kind.
func forwardTierName(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := loyaltyv1.NewTierLifecycleServiceClient(conn)
	resp, err := origin.SuspendTier(ctx, &loyaltyv1.SuspendTierRequest{Reason: "live-forward-tier-name"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.TierLifecycleService/SuspendTier: %w", err)
	}
	rec := forwardTierNameRecord{
		Name:   resp.GetTier().GetName(),
		Status: resp.GetResult().GetStatus(),
	}
	sinks := []forwardTierNameSink{
		forwardTierNameExpenseReportCalculation{client: expensesv1.NewExpenseReportCalculationServiceClient(conn)},
		forwardTierNameConcessionStandCalculation{client: concessionsv1.NewConcessionStandCalculationServiceClient(conn)},
	}
	return sinks[0].Deliver(ctx, rec)
}

// forwardTierNameSink is where forwardTierName hands each record.
type forwardTierNameSink interface {
	Deliver(ctx context.Context, rec forwardTierNameRecord) error
}

// forwardTierNameRecord is what forwardTierName keeps of each SuspendTier response.
type forwardTierNameRecord struct {
	Name   string
	Status string
}

// forwardTierNameExpenseReportCalculation passes records to acme.expenses.v1.ExpenseReportCalculationService.
type forwardTierNameExpenseReportCalculation struct {
	client expensesv1.ExpenseReportCalculationServiceClient
}

func (s forwardTierNameExpenseReportCalculation) Deliver(ctx context.Context, rec forwardTierNameRecord) error {
	_, err := s.client.ExplainExpenseReportCalculation(ctx, &expensesv1.ExplainExpenseReportCalculationRequest{Reason: rec.Name, ExpenseReport: &expensesv1.ExpenseReport{Notes: rec.Status}})
	return err
}

// forwardTierNameConcessionStandCalculation writes records to acme.concessions.v1.ConcessionStandCalculationService.
type forwardTierNameConcessionStandCalculation struct {
	client concessionsv1.ConcessionStandCalculationServiceClient
}

func (s forwardTierNameConcessionStandCalculation) Deliver(ctx context.Context, rec forwardTierNameRecord) error {
	_, err := s.client.QuoteConcessionStand(ctx, &concessionsv1.QuoteConcessionStandRequest{Reason: rec.Name, ConcessionStandId: rec.Status})
	return err
}
