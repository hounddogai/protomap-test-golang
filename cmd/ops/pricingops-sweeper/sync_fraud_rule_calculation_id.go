package main

import (
	"context"
	"fmt"
	"log/slog"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncFraudRuleCalculationID reads acme.fraud.v1.FraudRuleCalculationService/ExplainFraudRuleCalculation and hands what it keeps to the sink of its kind.
func syncFraudRuleCalculationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := fraudv1.NewFraudRuleCalculationServiceClient(conn)
	got, err := source.ExplainFraudRuleCalculation(ctx, &fraudv1.ExplainFraudRuleCalculationRequest{Reason: "nightly-sync-fraud-rule-calculation-id"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.FraudRuleCalculationService/ExplainFraudRuleCalculation: %w", err)
	}
	record := syncFraudRuleCalculationIDRecord{
		FraudRuleID: text.Normalize(got.GetFraudRule().GetFraudRuleId()),
		Name:        text.Normalize(got.GetFraudRule().GetName()),
		Message:     got.GetOutcome().GetMessage(),
	}
	return deliverSyncFraudRuleCalculationID(ctx, "building-calculation", record, conn)
}

// syncFraudRuleCalculationIDDestination is where syncFraudRuleCalculationID hands each record.
type syncFraudRuleCalculationIDDestination interface {
	Deliver(ctx context.Context, rec syncFraudRuleCalculationIDRecord) error
}

// syncFraudRuleCalculationIDRecord is what syncFraudRuleCalculationID keeps of each ExplainFraudRuleCalculation response.
type syncFraudRuleCalculationIDRecord struct {
	FraudRuleID string
	Name        string
	Message     string
}

// syncFraudRuleCalculationIDBuildingCalculation passes records to acme.workplaces.v1.BuildingCalculationService.
type syncFraudRuleCalculationIDBuildingCalculation struct {
	client workplacesv1.BuildingCalculationServiceClient
}

func (s syncFraudRuleCalculationIDBuildingCalculation) Deliver(ctx context.Context, rec syncFraudRuleCalculationIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetBuildingRates, &workplacesv1.GetBuildingRatesRequest{BuildingId: rec.FraudRuleID})
	return err
}

// syncFraudRuleCalculationIDDisputeImport writes records to acme.payments.v1.DisputeImportService.
type syncFraudRuleCalculationIDDisputeImport struct {
	client paymentsv1.DisputeImportServiceClient
}

func (s syncFraudRuleCalculationIDDisputeImport) Deliver(ctx context.Context, rec syncFraudRuleCalculationIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListDisputeImports, &paymentsv1.ListDisputeImportsRequest{Filter: &paymentsv1.ListDisputeImportsRequest_Filter{Query: rec.Message, Region: rec.Name}, OrderBy: rec.FraudRuleID})
	return err
}

// syncFraudRuleCalculationIDLogOnly only logs, for kinds no service takes yet.
type syncFraudRuleCalculationIDLogOnly struct{}

func (syncFraudRuleCalculationIDLogOnly) Deliver(ctx context.Context, rec syncFraudRuleCalculationIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "fraudruleid", rec.FraudRuleID)
	return nil
}

// deliverSyncFraudRuleCalculationID hands a record to the sink of its kind.
func deliverSyncFraudRuleCalculationID(ctx context.Context, kind string, rec syncFraudRuleCalculationIDRecord, conn grpc.ClientConnInterface) error {
	var sink syncFraudRuleCalculationIDDestination = syncFraudRuleCalculationIDLogOnly{}
	switch kind {
	case "building-calculation":
		sink = syncFraudRuleCalculationIDBuildingCalculation{client: workplacesv1.NewBuildingCalculationServiceClient(conn)}
	case "dispute-import":
		sink = syncFraudRuleCalculationIDDisputeImport{client: paymentsv1.NewDisputeImportServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
