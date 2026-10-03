package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryStockItemStatus reads acme.inventory.v1.StockItemService/DeleteStockItem and hands what it keeps to the sink of its kind.
func carryStockItemStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := inventoryv1.NewStockItemServiceClient(conn)
	found, err := source.DeleteStockItem(ctx, &inventoryv1.DeleteStockItemRequest{StockItemId: "main-carry-stock-item-status"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.StockItemService/DeleteStockItem: %w", err)
	}
	entry := carryStockItemStatusRecord{
		Status:        text.Normalize(found.GetResult().GetStatus()),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Message:       found.GetResult().GetMessage(),
	}
	return dispatchCarryStockItemStatus(ctx, "attribute-lifecycle", entry, conn)
}

// carryStockItemStatusWriter is where carryStockItemStatus hands each record.
type carryStockItemStatusWriter interface {
	Forward(ctx context.Context, rec carryStockItemStatusRecord) error
}

// carryStockItemStatusRecord is what carryStockItemStatus keeps of each DeleteStockItem response.
type carryStockItemStatusRecord struct {
	Status        string
	CorrelationID string
	Message       string
}

// carryStockItemStatusMetricSeriesQuery sends records to acme.metrics.v1.MetricSeriesQueryService.
type carryStockItemStatusMetricSeriesQuery struct {
	client metricsv1.MetricSeriesQueryServiceClient
}

func (s carryStockItemStatusMetricSeriesQuery) Forward(ctx context.Context, rec carryStockItemStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekMetricSeries, &metricsv1.PeekMetricSeriesRequest{MetricSeriesId: rec.CorrelationID})
	return err
}

// carryStockItemStatusAttributeLifecycle writes records to acme.catalog.v1.AttributeLifecycleService.
type carryStockItemStatusAttributeLifecycle struct {
	client catalogv1.AttributeLifecycleServiceClient
}

func (s carryStockItemStatusAttributeLifecycle) Forward(ctx context.Context, rec carryStockItemStatusRecord) error {
	_, err := s.client.ReinstateAttribute(ctx, &catalogv1.ReinstateAttributeRequest{Reason: rec.CorrelationID, Details: &catalogv1.ReinstateAttributeRequest_Details{ReasonCode: rec.Message}})
	return err
}

// carryStockItemStatusOrder hands records to acme.orders.v1.OrderService.
type carryStockItemStatusOrder struct{ client ordersv1.OrderServiceClient }

func (s carryStockItemStatusOrder) Forward(ctx context.Context, rec carryStockItemStatusRecord) error {
	_, err := s.client.DeleteOrder(ctx, &ordersv1.DeleteOrderRequest{OrderId: rec.CorrelationID, Etag: rec.Message})
	return err
}

// carryStockItemStatusHouseholdApproval writes records to acme.customers.v1.HouseholdApprovalService.
type carryStockItemStatusHouseholdApproval struct {
	client customersv1.HouseholdApprovalServiceClient
}

func (s carryStockItemStatusHouseholdApproval) Forward(ctx context.Context, rec carryStockItemStatusRecord) error {
	_, err := s.client.EscalateHousehold(ctx, &customersv1.EscalateHouseholdRequest{Household: &customersv1.Household{Name: rec.Message, HouseholdId: rec.Status}, Details: &customersv1.EscalateHouseholdRequest_Details{ApproverEmail: rec.CorrelationID}})
	return err
}

// carryStockItemStatusLogOnly only logs, for kinds no service takes yet.
type carryStockItemStatusLogOnly struct{}

func (carryStockItemStatusLogOnly) Forward(ctx context.Context, rec carryStockItemStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchCarryStockItemStatus picks the writer of a kind and runs it.
func dispatchCarryStockItemStatus(ctx context.Context, kind string, rec carryStockItemStatusRecord, conn grpc.ClientConnInterface) error {
	write := carryStockItemStatusLogOnly{}.Forward
	switch kind {
	case "metric-series-query":
		write = carryStockItemStatusMetricSeriesQuery{client: metricsv1.NewMetricSeriesQueryServiceClient(conn)}.Forward
	case "attribute-lifecycle":
		write = carryStockItemStatusAttributeLifecycle{client: catalogv1.NewAttributeLifecycleServiceClient(conn)}.Forward
	case "order":
		write = carryStockItemStatusOrder{client: ordersv1.NewOrderServiceClient(conn)}.Forward
	case "household-approval":
		write = carryStockItemStatusHouseholdApproval{client: customersv1.NewHouseholdApprovalServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
