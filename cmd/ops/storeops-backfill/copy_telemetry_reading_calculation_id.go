package main

import (
	"context"
	"fmt"

	contractsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/contracts/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	telematicsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telematics/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyTelemetryReadingCalculationID reads acme.telematics.v1.TelemetryReadingCalculationService/ExplainTelemetryReadingCalculation and hands what it keeps to the sink of its kind.
func copyTelemetryReadingCalculationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := telematicsv1.NewTelemetryReadingCalculationServiceClient(conn)
	found, err := upstream.ExplainTelemetryReadingCalculation(ctx, &telematicsv1.ExplainTelemetryReadingCalculationRequest{TelemetryReadingId: "default-copy-telemetry-reading-calculation-id"})
	if err != nil {
		return fmt.Errorf("acme.telematics.v1.TelemetryReadingCalculationService/ExplainTelemetryReadingCalculation: %w", err)
	}
	rec := copyTelemetryReadingCalculationIDRecord{
		CorrelationID:                 text.Normalize(found.GetResult().GetCorrelationId()),
		TelemetryReadingCorrelationID: found.GetTelemetryReading().GetCorrelationId(),
	}
	sinks := []copyTelemetryReadingCalculationIDWriter{
		copyTelemetryReadingCalculationIDContractQuery{client: contractsv1.NewContractQueryServiceClient(conn)},
		copyTelemetryReadingCalculationIDManifestCalculation{client: shippingv1.NewManifestCalculationServiceClient(conn)},
		copyTelemetryReadingCalculationIDOrderCalculation{client: ordersv1.NewOrderCalculationServiceClient(conn)},
	}
	return sinks[2].Push(ctx, rec)
}

// copyTelemetryReadingCalculationIDWriter is where copyTelemetryReadingCalculationID hands each record.
type copyTelemetryReadingCalculationIDWriter interface {
	Push(ctx context.Context, rec copyTelemetryReadingCalculationIDRecord) error
}

// copyTelemetryReadingCalculationIDRecord is what copyTelemetryReadingCalculationID keeps of each ExplainTelemetryReadingCalculation response.
type copyTelemetryReadingCalculationIDRecord struct {
	CorrelationID                 string
	TelemetryReadingCorrelationID string
}

// copyTelemetryReadingCalculationIDContractQuery hands records to acme.contracts.v1.ContractQueryService.
type copyTelemetryReadingCalculationIDContractQuery struct {
	client contractsv1.ContractQueryServiceClient
}

func (s copyTelemetryReadingCalculationIDContractQuery) Push(ctx context.Context, rec copyTelemetryReadingCalculationIDRecord) error {
	_, err := s.client.BrowseContracts(ctx, &contractsv1.BrowseContractsRequest{Filter: &contractsv1.BrowseContractsRequest_Filter{Query: rec.TelemetryReadingCorrelationID}})
	return err
}

// copyTelemetryReadingCalculationIDManifestCalculation sends records to acme.shipping.v1.ManifestCalculationService.
type copyTelemetryReadingCalculationIDManifestCalculation struct {
	client shippingv1.ManifestCalculationServiceClient
}

func (s copyTelemetryReadingCalculationIDManifestCalculation) Push(ctx context.Context, rec copyTelemetryReadingCalculationIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SimulateManifest, &shippingv1.SimulateManifestRequest{ManifestId: rec.TelemetryReadingCorrelationID})
	return err
}

// copyTelemetryReadingCalculationIDOrderCalculation writes records to acme.orders.v1.OrderCalculationService.
type copyTelemetryReadingCalculationIDOrderCalculation struct {
	client ordersv1.OrderCalculationServiceClient
}

func (s copyTelemetryReadingCalculationIDOrderCalculation) Push(ctx context.Context, rec copyTelemetryReadingCalculationIDRecord) error {
	_, err := s.client.SimulateOrder(ctx, &ordersv1.SimulateOrderRequest{OrderId: rec.TelemetryReadingCorrelationID, Details: &ordersv1.SimulateOrderRequest_Details{CurrencyCode: rec.CorrelationID}})
	return err
}
