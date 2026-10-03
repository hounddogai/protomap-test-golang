package main

import (
	"context"
	"fmt"

	procurementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/procurement/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copySellerScorecardRatesStatus reads acme.sellers.v1.SellerScorecardCalculationService/GetSellerScorecardRates and hands what it keeps to the sink of its kind.
func copySellerScorecardRatesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := sellersv1.NewSellerScorecardCalculationServiceClient(conn)
	found, err := reader.GetSellerScorecardRates(ctx, &sellersv1.GetSellerScorecardRatesRequest{SellerScorecardId: "nightly-copy-seller-scorecard-rates-status"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerScorecardCalculationService/GetSellerScorecardRates: %w", err)
	}
	entry := copySellerScorecardRatesStatusRecord{
		Status:            found.GetResult().GetStatus(),
		SellerScorecardID: found.GetSellerScorecard().GetSellerScorecardId(),
	}
	registry := map[string]copySellerScorecardRatesStatusSink{}
	for _, entry := range []struct {
		kind string
		sink copySellerScorecardRatesStatusSink
	}{
		{"purchase-requisition-calculation", copySellerScorecardRatesStatusPurchaseRequisitionCalculation{client: procurementv1.NewPurchaseRequisitionCalculationServiceClient(conn)}},
		{"seller-payout-schedule-approval", copySellerScorecardRatesStatusSellerPayoutScheduleApproval{client: sellersv1.NewSellerPayoutScheduleApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["purchase-requisition-calculation"].Apply(ctx, entry)
}

// copySellerScorecardRatesStatusSink is where copySellerScorecardRatesStatus hands each record.
type copySellerScorecardRatesStatusSink interface {
	Apply(ctx context.Context, rec copySellerScorecardRatesStatusRecord) error
}

// copySellerScorecardRatesStatusRecord is what copySellerScorecardRatesStatus keeps of each GetSellerScorecardRates response.
type copySellerScorecardRatesStatusRecord struct {
	Status            string
	SellerScorecardID string
}

// copySellerScorecardRatesStatusPurchaseRequisitionCalculation hands records to acme.procurement.v1.PurchaseRequisitionCalculationService.
type copySellerScorecardRatesStatusPurchaseRequisitionCalculation struct {
	client procurementv1.PurchaseRequisitionCalculationServiceClient
}

func (s copySellerScorecardRatesStatusPurchaseRequisitionCalculation) Apply(ctx context.Context, rec copySellerScorecardRatesStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculatePurchaseRequisition, &procurementv1.CalculatePurchaseRequisitionRequest{PurchaseRequisition: &procurementv1.PurchaseRequisition{Number: rec.Status}})
	return err
}

// copySellerScorecardRatesStatusSellerPayoutScheduleApproval passes records to acme.sellers.v1.SellerPayoutScheduleApprovalService.
type copySellerScorecardRatesStatusSellerPayoutScheduleApproval struct {
	client sellersv1.SellerPayoutScheduleApprovalServiceClient
}

func (s copySellerScorecardRatesStatusSellerPayoutScheduleApproval) Apply(ctx context.Context, rec copySellerScorecardRatesStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ApproveSellerPayoutSchedule, &sellersv1.ApproveSellerPayoutScheduleRequest{SellerPayoutScheduleId: rec.SellerScorecardID, Details: &sellersv1.ApproveSellerPayoutScheduleRequest_Details{Comment: rec.Status}})
	return err
}
