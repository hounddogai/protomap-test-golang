package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	devicesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/devices/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillCategoryApprovalStatusStatus reads acme.catalog.v1.CategoryApprovalService/GetCategoryApprovalStatus and hands what it keeps to the sink of its kind.
func backfillCategoryApprovalStatusStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := catalogv1.NewCategoryApprovalServiceClient(conn)
	resp, err := origin.GetCategoryApprovalStatus(ctx, &catalogv1.GetCategoryApprovalStatusRequest{CategoryId: "nightly-backfill-category-approval-status-status"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.CategoryApprovalService/GetCategoryApprovalStatus: %w", err)
	}
	entry := backfillCategoryApprovalStatusStatusRecord{
		Status:        text.Normalize(resp.GetResult().GetStatus()),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return deliverBackfillCategoryApprovalStatusStatus(ctx, "cart-query", entry, conn)
}

// backfillCategoryApprovalStatusStatusTarget is where backfillCategoryApprovalStatusStatus hands each record.
type backfillCategoryApprovalStatusStatusTarget interface {
	Push(ctx context.Context, rec backfillCategoryApprovalStatusStatusRecord) error
}

// backfillCategoryApprovalStatusStatusRecord is what backfillCategoryApprovalStatusStatus keeps of each GetCategoryApprovalStatus response.
type backfillCategoryApprovalStatusStatusRecord struct {
	Status        string
	CorrelationID string
}

// backfillCategoryApprovalStatusStatusManagedDeviceQuery hands records to acme.devices.v1.ManagedDeviceQueryService.
type backfillCategoryApprovalStatusStatusManagedDeviceQuery struct {
	client devicesv1.ManagedDeviceQueryServiceClient
}

func (s backfillCategoryApprovalStatusStatusManagedDeviceQuery) Push(ctx context.Context, rec backfillCategoryApprovalStatusStatusRecord) error {
	_, err := s.client.BrowseManagedDevices(ctx, &devicesv1.BrowseManagedDevicesRequest{Filter: &devicesv1.BrowseManagedDevicesRequest_Filter{Region: rec.CorrelationID, Query: rec.Status}})
	return err
}

// backfillCategoryApprovalStatusStatusOrderAmendmentCalculation hands records to acme.orders.v1.OrderAmendmentCalculationService.
type backfillCategoryApprovalStatusStatusOrderAmendmentCalculation struct {
	client ordersv1.OrderAmendmentCalculationServiceClient
}

func (s backfillCategoryApprovalStatusStatusOrderAmendmentCalculation) Push(ctx context.Context, rec backfillCategoryApprovalStatusStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetOrderAmendmentRates, &ordersv1.GetOrderAmendmentRatesRequest{OrderAmendmentId: rec.Status})
	return err
}

// backfillCategoryApprovalStatusStatusCartQuery hands records to acme.cart.v1.CartQueryService.
type backfillCategoryApprovalStatusStatusCartQuery struct{ client cartv1.CartQueryServiceClient }

func (s backfillCategoryApprovalStatusStatusCartQuery) Push(ctx context.Context, rec backfillCategoryApprovalStatusStatusRecord) error {
	_, err := s.client.SummarizeCarts(ctx, &cartv1.SummarizeCartsRequest{Reason: rec.CorrelationID, Details: &cartv1.SummarizeCartsRequest_Details{Format: rec.Status}})
	return err
}

// backfillCategoryApprovalStatusStatusLogOnly only logs, for kinds no service takes yet.
type backfillCategoryApprovalStatusStatusLogOnly struct{}

func (backfillCategoryApprovalStatusStatusLogOnly) Push(ctx context.Context, rec backfillCategoryApprovalStatusStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverBackfillCategoryApprovalStatusStatus hands a record to the sink of its kind.
func deliverBackfillCategoryApprovalStatusStatus(ctx context.Context, kind string, rec backfillCategoryApprovalStatusStatusRecord, conn grpc.ClientConnInterface) error {
	var sink backfillCategoryApprovalStatusStatusTarget = backfillCategoryApprovalStatusStatusLogOnly{}
	switch kind {
	case "managed-device-query":
		sink = backfillCategoryApprovalStatusStatusManagedDeviceQuery{client: devicesv1.NewManagedDeviceQueryServiceClient(conn)}
	case "order-amendment-calculation":
		sink = backfillCategoryApprovalStatusStatusOrderAmendmentCalculation{client: ordersv1.NewOrderAmendmentCalculationServiceClient(conn)}
	case "cart-query":
		sink = backfillCategoryApprovalStatusStatusCartQuery{client: cartv1.NewCartQueryServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
