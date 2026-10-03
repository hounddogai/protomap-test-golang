package main

import (
	"context"
	"fmt"

	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	datasetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datasets/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillDatasetID reads acme.datasets.v1.DatasetService/GetDataset and hands what it keeps to the sink of its kind.
func backfillDatasetID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := datasetsv1.NewDatasetServiceClient(conn)
	got, err := reader.GetDataset(ctx, &datasetsv1.GetDatasetRequest{DatasetId: "primary-backfill-dataset-id"})
	if err != nil {
		return fmt.Errorf("acme.datasets.v1.DatasetService/GetDataset: %w", err)
	}
	entry := backfillDatasetIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
	}
	return actOnBackfillDatasetID(ctx, "concession-stand-query", entry, conn)
}

// backfillDatasetIDWriter is where backfillDatasetID hands each record.
type backfillDatasetIDWriter interface {
	Deliver(ctx context.Context, rec backfillDatasetIDRecord) error
}

// backfillDatasetIDRecord is what backfillDatasetID keeps of each GetDataset response.
type backfillDatasetIDRecord struct {
	CorrelationID string
	Status        string
}

// backfillDatasetIDSellerCalculation hands records to acme.sellers.v1.SellerCalculationService.
type backfillDatasetIDSellerCalculation struct {
	client sellersv1.SellerCalculationServiceClient
}

func (s backfillDatasetIDSellerCalculation) Deliver(ctx context.Context, rec backfillDatasetIDRecord) error {
	_, err := s.client.GetSellerRates(ctx, &sellersv1.GetSellerRatesRequest{SellerId: rec.CorrelationID})
	return err
}

// backfillDatasetIDCarrierRateApproval hands records to acme.shipping.v1.CarrierRateApprovalService.
type backfillDatasetIDCarrierRateApproval struct {
	client shippingv1.CarrierRateApprovalServiceClient
}

func (s backfillDatasetIDCarrierRateApproval) Deliver(ctx context.Context, rec backfillDatasetIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetCarrierRateApprovalStatus, &shippingv1.GetCarrierRateApprovalStatusRequest{CarrierRateId: rec.CorrelationID})
	return err
}

// backfillDatasetIDPriceListWorkflow writes records to acme.pricing.v1.PriceListWorkflowService.
type backfillDatasetIDPriceListWorkflow struct {
	client pricingv1.PriceListWorkflowServiceClient
}

func (s backfillDatasetIDPriceListWorkflow) Deliver(ctx context.Context, rec backfillDatasetIDRecord) error {
	_, err := s.client.ListPriceListWorkflows(ctx, &pricingv1.ListPriceListWorkflowsRequest{Filter: &pricingv1.ListPriceListWorkflowsRequest_Filter{Query: rec.CorrelationID}})
	return err
}

// backfillDatasetIDConcessionStandQuery hands records to acme.concessions.v1.ConcessionStandQueryService.
type backfillDatasetIDConcessionStandQuery struct {
	client concessionsv1.ConcessionStandQueryServiceClient
}

func (s backfillDatasetIDConcessionStandQuery) Deliver(ctx context.Context, rec backfillDatasetIDRecord) error {
	_, err := s.client.LookupConcessionStand(ctx, &concessionsv1.LookupConcessionStandRequest{ConcessionStandId: rec.Status})
	return err
}

// actOnBackfillDatasetID runs the action registered for kind.
func actOnBackfillDatasetID(ctx context.Context, kind string, rec backfillDatasetIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"seller-calculation": func(ctx context.Context) error {
			return backfillDatasetIDSellerCalculation{client: sellersv1.NewSellerCalculationServiceClient(conn)}.Deliver(ctx, rec)
		},
		"carrier-rate-approval": func(ctx context.Context) error {
			return backfillDatasetIDCarrierRateApproval{client: shippingv1.NewCarrierRateApprovalServiceClient(conn)}.Deliver(ctx, rec)
		},
		"price-list-workflow": func(ctx context.Context) error {
			return backfillDatasetIDPriceListWorkflow{client: pricingv1.NewPriceListWorkflowServiceClient(conn)}.Deliver(ctx, rec)
		},
		"concession-stand-query": func(ctx context.Context) error {
			return backfillDatasetIDConcessionStandQuery{client: concessionsv1.NewConcessionStandQueryServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
