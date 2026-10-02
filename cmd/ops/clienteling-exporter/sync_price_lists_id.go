package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncPriceListsID reads acme.pricing.v1.PriceListQueryService/SummarizePriceLists and hands what it keeps to the sink of its kind.
func syncPriceListsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := pricingv1.NewPriceListQueryServiceClient(conn)
	resp, err := source.SummarizePriceLists(ctx, &pricingv1.SummarizePriceListsRequest{PriceListId: "default-sync-price-lists-id"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.PriceListQueryService/SummarizePriceLists: %w", err)
	}
	rec := syncPriceListsIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Message:       resp.GetResult().GetMessage(),
	}
	return deliverSyncPriceListsID(ctx, "seller-scorecard-lifecycle", rec, conn)
}

// syncPriceListsIDSink is where syncPriceListsID hands each record.
type syncPriceListsIDSink interface {
	Push(ctx context.Context, rec syncPriceListsIDRecord) error
}

// syncPriceListsIDRecord is what syncPriceListsID keeps of each SummarizePriceLists response.
type syncPriceListsIDRecord struct {
	CorrelationID string
	Message       string
}

// syncPriceListsIDRefundReporting passes records to acme.payments.v1.RefundReportingService.
type syncPriceListsIDRefundReporting struct {
	client paymentsv1.RefundReportingServiceClient
}

func (s syncPriceListsIDRefundReporting) Push(ctx context.Context, rec syncPriceListsIDRecord) error {
	_, err := s.client.CountRefundTotals(ctx, &paymentsv1.CountRefundTotalsRequest{Filter: &paymentsv1.CountRefundTotalsRequest_Filter{Region: rec.CorrelationID, Query: rec.Message}})
	return err
}

// syncPriceListsIDPreferenceLifecycle passes records to acme.customers.v1.PreferenceLifecycleService.
type syncPriceListsIDPreferenceLifecycle struct {
	client customersv1.PreferenceLifecycleServiceClient
}

func (s syncPriceListsIDPreferenceLifecycle) Push(ctx context.Context, rec syncPriceListsIDRecord) error {
	_, err := s.client.ExpirePreference(ctx, &customersv1.ExpirePreferenceRequest{Reason: rec.CorrelationID})
	return err
}

// syncPriceListsIDSellerScorecardLifecycle hands records to acme.sellers.v1.SellerScorecardLifecycleService.
type syncPriceListsIDSellerScorecardLifecycle struct {
	client sellersv1.SellerScorecardLifecycleServiceClient
}

func (s syncPriceListsIDSellerScorecardLifecycle) Push(ctx context.Context, rec syncPriceListsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExpireSellerScorecard, &sellersv1.ExpireSellerScorecardRequest{Reason: rec.Message, SellerScorecardId: rec.CorrelationID})
	return err
}

// syncPriceListsIDBrandCalculation writes records to acme.catalog.v1.BrandCalculationService.
type syncPriceListsIDBrandCalculation struct {
	client catalogv1.BrandCalculationServiceClient
}

func (s syncPriceListsIDBrandCalculation) Push(ctx context.Context, rec syncPriceListsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.EstimateBrand, &catalogv1.EstimateBrandRequest{BrandId: rec.Message})
	return err
}

// syncPriceListsIDLogOnly only logs, for kinds no service takes yet.
type syncPriceListsIDLogOnly struct{}

func (syncPriceListsIDLogOnly) Push(ctx context.Context, rec syncPriceListsIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverSyncPriceListsID hands a record to the sink of its kind.
func deliverSyncPriceListsID(ctx context.Context, kind string, rec syncPriceListsIDRecord, conn grpc.ClientConnInterface) error {
	var sink syncPriceListsIDSink = syncPriceListsIDLogOnly{}
	switch kind {
	case "refund-reporting":
		sink = syncPriceListsIDRefundReporting{client: paymentsv1.NewRefundReportingServiceClient(conn)}
	case "preference-lifecycle":
		sink = syncPriceListsIDPreferenceLifecycle{client: customersv1.NewPreferenceLifecycleServiceClient(conn)}
	case "seller-scorecard-lifecycle":
		sink = syncPriceListsIDSellerScorecardLifecycle{client: sellersv1.NewSellerScorecardLifecycleServiceClient(conn)}
	case "brand-calculation":
		sink = syncPriceListsIDBrandCalculation{client: catalogv1.NewBrandCalculationServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
