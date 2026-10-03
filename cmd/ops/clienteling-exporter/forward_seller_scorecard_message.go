package main

import (
	"context"
	"fmt"

	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	telematicsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telematics/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardSellerScorecardMessage reads acme.sellers.v1.SellerScorecardLifecycleService/TerminateSellerScorecard and hands what it keeps to the sink of its kind.
func forwardSellerScorecardMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := sellersv1.NewSellerScorecardLifecycleServiceClient(conn)
	got, err := reader.TerminateSellerScorecard(ctx, &sellersv1.TerminateSellerScorecardRequest{Reason: "live-forward-seller-scorecard-message"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerScorecardLifecycleService/TerminateSellerScorecard: %w", err)
	}
	record := forwardSellerScorecardMessageRecord{
		Message:       got.GetOutcome().GetMessage(),
		CorrelationID: got.GetResult().GetCorrelationId(),
		ReferenceID:   text.Normalize(got.GetOutcome().GetReferenceId()),
	}
	sinks := map[string]forwardSellerScorecardMessageSink{
		"telemetry-reading-calculation": forwardSellerScorecardMessageTelemetryReadingCalculation{client: telematicsv1.NewTelemetryReadingCalculationServiceClient(conn)},
		"supplier-query":                forwardSellerScorecardMessageSupplierQuery{client: suppliersv1.NewSupplierQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "supplier-query" {
			continue
		}
		if err := sink.Apply(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// forwardSellerScorecardMessageSink is where forwardSellerScorecardMessage hands each record.
type forwardSellerScorecardMessageSink interface {
	Apply(ctx context.Context, rec forwardSellerScorecardMessageRecord) error
}

// forwardSellerScorecardMessageRecord is what forwardSellerScorecardMessage keeps of each TerminateSellerScorecard response.
type forwardSellerScorecardMessageRecord struct {
	Message       string
	CorrelationID string
	ReferenceID   string
}

// forwardSellerScorecardMessageTelemetryReadingCalculation passes records to acme.telematics.v1.TelemetryReadingCalculationService.
type forwardSellerScorecardMessageTelemetryReadingCalculation struct {
	client telematicsv1.TelemetryReadingCalculationServiceClient
}

func (s forwardSellerScorecardMessageTelemetryReadingCalculation) Apply(ctx context.Context, rec forwardSellerScorecardMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainTelemetryReadingCalculation, &telematicsv1.ExplainTelemetryReadingCalculationRequest{TelemetryReading: &telematicsv1.TelemetryReading{CorrelationId: rec.CorrelationID}})
	return err
}

// forwardSellerScorecardMessageSupplierQuery writes records to acme.suppliers.v1.SupplierQueryService.
type forwardSellerScorecardMessageSupplierQuery struct {
	client suppliersv1.SupplierQueryServiceClient
}

func (s forwardSellerScorecardMessageSupplierQuery) Apply(ctx context.Context, rec forwardSellerScorecardMessageRecord) error {
	_, err := s.client.BrowseSuppliers(ctx, &suppliersv1.BrowseSuppliersRequest{Filter: &suppliersv1.BrowseSuppliersRequest_Filter{Region: rec.Message}, OrderBy: rec.CorrelationID})
	return err
}
