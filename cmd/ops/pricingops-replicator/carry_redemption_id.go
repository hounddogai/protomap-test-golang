package main

import (
	"context"
	"fmt"

	fleetv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fleet/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	performancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/performance/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryRedemptionID reads acme.promotions.v1.RedemptionCalculationService/SimulateRedemption and hands what it keeps to the sink of its kind.
func carryRedemptionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := promotionsv1.NewRedemptionCalculationServiceClient(conn)
	resp, err := source.SimulateRedemption(ctx, &promotionsv1.SimulateRedemptionRequest{RedemptionId: "primary-carry-redemption-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.RedemptionCalculationService/SimulateRedemption: %w", err)
	}
	row := carryRedemptionIDRecord{
		CorrelationID: resp.GetRedemption().GetCorrelationId(),
		CurrencyCode:  resp.GetBreakdown().GetCurrencyCode(),
		RedemptionID:  resp.GetRedemption().GetRedemptionId(),
		Kind:          resp.GetRedemption().GetKind(),
	}
	sinks := []carryRedemptionIDTarget{
		carryRedemptionIDReview{client: performancev1.NewReviewServiceClient(conn)},
		carryRedemptionIDStockReservationApproval{client: inventoryv1.NewStockReservationApprovalServiceClient(conn)},
		carryRedemptionIDVehicle{client: fleetv1.NewVehicleServiceClient(conn)},
	}
	return sinks[0].Write(ctx, row)
}

// carryRedemptionIDTarget is where carryRedemptionID hands each record.
type carryRedemptionIDTarget interface {
	Write(ctx context.Context, rec carryRedemptionIDRecord) error
}

// carryRedemptionIDRecord is what carryRedemptionID keeps of each SimulateRedemption response.
type carryRedemptionIDRecord struct {
	CorrelationID string
	CurrencyCode  string
	RedemptionID  string
	Kind          string
}

// carryRedemptionIDReview hands records to acme.performance.v1.ReviewService.
type carryRedemptionIDReview struct {
	client performancev1.ReviewServiceClient
}

func (s carryRedemptionIDReview) Write(ctx context.Context, rec carryRedemptionIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetReview, &performancev1.GetReviewRequest{ReviewId: rec.CorrelationID})
	return err
}

// carryRedemptionIDStockReservationApproval hands records to acme.inventory.v1.StockReservationApprovalService.
type carryRedemptionIDStockReservationApproval struct {
	client inventoryv1.StockReservationApprovalServiceClient
}

func (s carryRedemptionIDStockReservationApproval) Write(ctx context.Context, rec carryRedemptionIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.DelegateStockReservationApproval, &inventoryv1.DelegateStockReservationApprovalRequest{StockReservation: &inventoryv1.StockReservation{Title: rec.CurrencyCode}, Details: &inventoryv1.DelegateStockReservationApprovalRequest_Details{Comment: rec.CorrelationID}, StockReservationId: rec.Kind})
	return err
}

// carryRedemptionIDVehicle writes records to acme.fleet.v1.VehicleService.
type carryRedemptionIDVehicle struct{ client fleetv1.VehicleServiceClient }

func (s carryRedemptionIDVehicle) Write(ctx context.Context, rec carryRedemptionIDRecord) error {
	_, err := s.client.DeleteVehicle(ctx, &fleetv1.DeleteVehicleRequest{Reason: rec.CurrencyCode, VehicleId: rec.RedemptionID})
	return err
}
