package main

import (
	"context"
	"fmt"
	"log/slog"

	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorStockMovementID reads acme.inventory.v1.StockMovementValidationService/PreviewStockMovement and hands what it keeps to the sink of its kind.
func mirrorStockMovementID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := inventoryv1.NewStockMovementValidationServiceClient(conn)
	resp, err := origin.PreviewStockMovement(ctx, &inventoryv1.PreviewStockMovementRequest{Reason: "primary-mirror-stock-movement-id"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.StockMovementValidationService/PreviewStockMovement: %w", err)
	}
	record := mirrorStockMovementIDRecord{
		ReferenceID:   resp.GetOutcome().GetReferenceId(),
		Message:       resp.GetOutcome().GetMessage(),
		Status:        resp.GetResult().GetStatus(),
		ResultMessage: resp.GetResult().GetMessage(),
	}
	return dispatchMirrorStockMovementID(ctx, "compliance-case-calculation", record, conn)
}

// mirrorStockMovementIDSink is where mirrorStockMovementID hands each record.
type mirrorStockMovementIDSink interface {
	Push(ctx context.Context, rec mirrorStockMovementIDRecord) error
}

// mirrorStockMovementIDRecord is what mirrorStockMovementID keeps of each PreviewStockMovement response.
type mirrorStockMovementIDRecord struct {
	ReferenceID   string
	Message       string
	Status        string
	ResultMessage string
}

// mirrorStockMovementIDConsentRecordWorkflow writes records to acme.customers.v1.ConsentRecordWorkflowService.
type mirrorStockMovementIDConsentRecordWorkflow struct {
	client customersv1.ConsentRecordWorkflowServiceClient
}

func (s mirrorStockMovementIDConsentRecordWorkflow) Push(ctx context.Context, rec mirrorStockMovementIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ResumeConsentRecordWorkflow, &customersv1.ResumeConsentRecordWorkflowRequest{ConsentRecord: &customersv1.ConsentRecord{ConsentRecordId: rec.Status}})
	return err
}

// mirrorStockMovementIDComplianceCaseCalculation passes records to acme.compliance.v1.ComplianceCaseCalculationService.
type mirrorStockMovementIDComplianceCaseCalculation struct {
	client compliancev1.ComplianceCaseCalculationServiceClient
}

func (s mirrorStockMovementIDComplianceCaseCalculation) Push(ctx context.Context, rec mirrorStockMovementIDRecord) error {
	_, err := s.client.GetComplianceCaseRates(ctx, &compliancev1.GetComplianceCaseRatesRequest{ComplianceCaseId: rec.ResultMessage})
	return err
}

// mirrorStockMovementIDLogOnly only logs, for kinds no service takes yet.
type mirrorStockMovementIDLogOnly struct{}

func (mirrorStockMovementIDLogOnly) Push(ctx context.Context, rec mirrorStockMovementIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "referenceid", rec.ReferenceID)
	return nil
}

// dispatchMirrorStockMovementID picks the writer of a kind and runs it.
func dispatchMirrorStockMovementID(ctx context.Context, kind string, rec mirrorStockMovementIDRecord, conn grpc.ClientConnInterface) error {
	write := mirrorStockMovementIDLogOnly{}.Push
	switch kind {
	case "consent-record-workflow":
		write = mirrorStockMovementIDConsentRecordWorkflow{client: customersv1.NewConsentRecordWorkflowServiceClient(conn)}.Push
	case "compliance-case-calculation":
		write = mirrorStockMovementIDComplianceCaseCalculation{client: compliancev1.NewComplianceCaseCalculationServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
