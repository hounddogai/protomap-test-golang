package main

import (
	"context"
	"fmt"
	"log/slog"

	budgetingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/budgeting/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	"google.golang.org/grpc"
)

// syncJobOpeningStatus reads acme.recruiting.v1.JobOpeningQueryService/PeekJobOpening and hands what it keeps to the sink of its kind.
func syncJobOpeningStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := recruitingv1.NewJobOpeningQueryServiceClient(conn)
	found, err := origin.PeekJobOpening(ctx, &recruitingv1.PeekJobOpeningRequest{JobOpeningId: "default-sync-job-opening-status"})
	if err != nil {
		return fmt.Errorf("acme.recruiting.v1.JobOpeningQueryService/PeekJobOpening: %w", err)
	}
	row := syncJobOpeningStatusRecord{
		Status:  found.GetResult().GetStatus(),
		Message: found.GetResult().GetMessage(),
	}
	return dispatchSyncJobOpeningStatus(ctx, "budget-calculation", row, conn)
}

// syncJobOpeningStatusTarget is where syncJobOpeningStatus hands each record.
type syncJobOpeningStatusTarget interface {
	Push(ctx context.Context, rec syncJobOpeningStatusRecord) error
}

// syncJobOpeningStatusRecord is what syncJobOpeningStatus keeps of each PeekJobOpening response.
type syncJobOpeningStatusRecord struct {
	Status  string
	Message string
}

// syncJobOpeningStatusBudgetCalculation passes records to acme.budgeting.v1.BudgetCalculationService.
type syncJobOpeningStatusBudgetCalculation struct {
	client budgetingv1.BudgetCalculationServiceClient
}

func (s syncJobOpeningStatusBudgetCalculation) Push(ctx context.Context, rec syncJobOpeningStatusRecord) error {
	_, err := s.client.ExplainBudgetCalculation(ctx, &budgetingv1.ExplainBudgetCalculationRequest{BudgetId: rec.Message})
	return err
}

// syncJobOpeningStatusConcessionStandCalculation writes records to acme.concessions.v1.ConcessionStandCalculationService.
type syncJobOpeningStatusConcessionStandCalculation struct {
	client concessionsv1.ConcessionStandCalculationServiceClient
}

func (s syncJobOpeningStatusConcessionStandCalculation) Push(ctx context.Context, rec syncJobOpeningStatusRecord) error {
	_, err := s.client.QuoteConcessionStand(ctx, &concessionsv1.QuoteConcessionStandRequest{ConcessionStand: &concessionsv1.ConcessionStand{ConcessionStandId: rec.Message}})
	return err
}

// syncJobOpeningStatusLogOnly only logs, for kinds no service takes yet.
type syncJobOpeningStatusLogOnly struct{}

func (syncJobOpeningStatusLogOnly) Push(ctx context.Context, rec syncJobOpeningStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchSyncJobOpeningStatus picks the writer of a kind and runs it.
func dispatchSyncJobOpeningStatus(ctx context.Context, kind string, rec syncJobOpeningStatusRecord, conn grpc.ClientConnInterface) error {
	write := syncJobOpeningStatusLogOnly{}.Push
	switch kind {
	case "budget-calculation":
		write = syncJobOpeningStatusBudgetCalculation{client: budgetingv1.NewBudgetCalculationServiceClient(conn)}.Push
	case "concession-stand-calculation":
		write = syncJobOpeningStatusConcessionStandCalculation{client: concessionsv1.NewConcessionStandCalculationServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
