package main

import (
	"context"
	"fmt"
	"log/slog"

	driversv1 "github.com/hounddogai/protomap-test-golang/gen/acme/drivers/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleDriverID reads acme.drivers.v1.DriverCalculationService/EstimateDriver and hands what it keeps to the sink of its kind.
func settleDriverID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := driversv1.NewDriverCalculationServiceClient(conn)
	got, err := reader.EstimateDriver(ctx, &driversv1.EstimateDriverRequest{DriverId: "current-settle-driver-id"})
	if err != nil {
		return fmt.Errorf("acme.drivers.v1.DriverCalculationService/EstimateDriver: %w", err)
	}
	record := settleDriverIDRecord{
		DriverID:      got.GetDriver().GetDriverId(),
		CurrencyCode:  got.GetBreakdown().GetCurrencyCode(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Status:        got.GetResult().GetStatus(),
	}
	return deliverSettleDriverID(ctx, "stock-movement-workflow", record, conn)
}

// settleDriverIDTarget is where settleDriverID hands each record.
type settleDriverIDTarget interface {
	Deliver(ctx context.Context, rec settleDriverIDRecord) error
}

// settleDriverIDRecord is what settleDriverID keeps of each EstimateDriver response.
type settleDriverIDRecord struct {
	DriverID      string
	CurrencyCode  string
	CorrelationID string
	Status        string
}

// settleDriverIDOrderNoteLifecycle sends records to acme.orders.v1.OrderNoteLifecycleService.
type settleDriverIDOrderNoteLifecycle struct {
	client ordersv1.OrderNoteLifecycleServiceClient
}

func (s settleDriverIDOrderNoteLifecycle) Deliver(ctx context.Context, rec settleDriverIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RenewOrderNote, &ordersv1.RenewOrderNoteRequest{Details: &ordersv1.RenewOrderNoteRequest_Details{ReasonCode: rec.CorrelationID}, OrderNoteId: rec.Status})
	return err
}

// settleDriverIDSynonymValidation hands records to acme.search.v1.SynonymValidationService.
type settleDriverIDSynonymValidation struct {
	client searchv1.SynonymValidationServiceClient
}

func (s settleDriverIDSynonymValidation) Deliver(ctx context.Context, rec settleDriverIDRecord) error {
	_, err := s.client.PreviewSynonym(ctx, &searchv1.PreviewSynonymRequest{SynonymId: rec.DriverID, Details: &searchv1.PreviewSynonymRequest_Details{Locale: rec.Status}, Synonym: &searchv1.Synonym{SynonymId: rec.CorrelationID}})
	return err
}

// settleDriverIDStockMovementWorkflow writes records to acme.inventory.v1.StockMovementWorkflowService.
type settleDriverIDStockMovementWorkflow struct {
	client inventoryv1.StockMovementWorkflowServiceClient
}

func (s settleDriverIDStockMovementWorkflow) Deliver(ctx context.Context, rec settleDriverIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListStockMovementWorkflows, &inventoryv1.ListStockMovementWorkflowsRequest{Filter: &inventoryv1.ListStockMovementWorkflowsRequest_Filter{Region: rec.CorrelationID}})
	return err
}

// settleDriverIDLogOnly only logs, for kinds no service takes yet.
type settleDriverIDLogOnly struct{}

func (settleDriverIDLogOnly) Deliver(ctx context.Context, rec settleDriverIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "driverid", rec.DriverID)
	return nil
}

// deliverSettleDriverID hands a record to the sink of its kind.
func deliverSettleDriverID(ctx context.Context, kind string, rec settleDriverIDRecord, conn grpc.ClientConnInterface) error {
	var sink settleDriverIDTarget = settleDriverIDLogOnly{}
	switch kind {
	case "order-note-lifecycle":
		sink = settleDriverIDOrderNoteLifecycle{client: ordersv1.NewOrderNoteLifecycleServiceClient(conn)}
	case "synonym-validation":
		sink = settleDriverIDSynonymValidation{client: searchv1.NewSynonymValidationServiceClient(conn)}
	case "stock-movement-workflow":
		sink = settleDriverIDStockMovementWorkflow{client: inventoryv1.NewStockMovementWorkflowServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
