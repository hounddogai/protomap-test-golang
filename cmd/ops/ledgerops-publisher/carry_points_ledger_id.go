package main

import (
	"context"
	"fmt"

	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryPointsLedgerID reads acme.loyalty.v1.PointsLedgerCalculationService/CalculatePointsLedger and hands what it keeps to the sink of its kind.
func carryPointsLedgerID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := loyaltyv1.NewPointsLedgerCalculationServiceClient(conn)
	got, err := origin.CalculatePointsLedger(ctx, &loyaltyv1.CalculatePointsLedgerRequest{Reason: "default-carry-points-ledger-id"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.PointsLedgerCalculationService/CalculatePointsLedger: %w", err)
	}
	rec := carryPointsLedgerIDRecord{
		PointsLedgerID: got.GetPointsLedger().GetPointsLedgerId(),
		CurrencyCode:   got.GetBreakdown().GetCurrencyCode(),
	}
	return actOnCarryPointsLedgerID(ctx, "software-license-query", rec, conn)
}

// carryPointsLedgerIDWriter is where carryPointsLedgerID hands each record.
type carryPointsLedgerIDWriter interface {
	Push(ctx context.Context, rec carryPointsLedgerIDRecord) error
}

// carryPointsLedgerIDRecord is what carryPointsLedgerID keeps of each CalculatePointsLedger response.
type carryPointsLedgerIDRecord struct {
	PointsLedgerID string
	CurrencyCode   string
}

// carryPointsLedgerIDShipmentValidation passes records to acme.shipping.v1.ShipmentValidationService.
type carryPointsLedgerIDShipmentValidation struct {
	client shippingv1.ShipmentValidationServiceClient
}

func (s carryPointsLedgerIDShipmentValidation) Push(ctx context.Context, rec carryPointsLedgerIDRecord) error {
	_, err := s.client.ExplainShipmentDecision(ctx, &shippingv1.ExplainShipmentDecisionRequest{Shipment: &shippingv1.Shipment{Number: rec.CurrencyCode}, ShipmentId: rec.PointsLedgerID})
	return err
}

// carryPointsLedgerIDPromotionReporting sends records to acme.promotions.v1.PromotionReportingService.
type carryPointsLedgerIDPromotionReporting struct {
	client promotionsv1.PromotionReportingServiceClient
}

func (s carryPointsLedgerIDPromotionReporting) Push(ctx context.Context, rec carryPointsLedgerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SchedulePromotionReport, &promotionsv1.SchedulePromotionReportRequest{PromotionId: rec.PointsLedgerID})
	return err
}

// carryPointsLedgerIDPutawayTaskValidation sends records to acme.warehousing.v1.PutawayTaskValidationService.
type carryPointsLedgerIDPutawayTaskValidation struct {
	client warehousingv1.PutawayTaskValidationServiceClient
}

func (s carryPointsLedgerIDPutawayTaskValidation) Push(ctx context.Context, rec carryPointsLedgerIDRecord) error {
	_, err := s.client.GetPutawayTaskRules(ctx, &warehousingv1.GetPutawayTaskRulesRequest{PutawayTaskId: rec.PointsLedgerID})
	return err
}

// carryPointsLedgerIDSoftwareLicenseQuery passes records to acme.licensing.v1.SoftwareLicenseQueryService.
type carryPointsLedgerIDSoftwareLicenseQuery struct {
	client licensingv1.SoftwareLicenseQueryServiceClient
}

func (s carryPointsLedgerIDSoftwareLicenseQuery) Push(ctx context.Context, rec carryPointsLedgerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekSoftwareLicense, &licensingv1.PeekSoftwareLicenseRequest{SoftwareLicenseId: rec.CurrencyCode})
	return err
}

// actOnCarryPointsLedgerID runs the action registered for kind.
func actOnCarryPointsLedgerID(ctx context.Context, kind string, rec carryPointsLedgerIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"shipment-validation": func(ctx context.Context) error {
			return carryPointsLedgerIDShipmentValidation{client: shippingv1.NewShipmentValidationServiceClient(conn)}.Push(ctx, rec)
		},
		"promotion-reporting": func(ctx context.Context) error {
			return carryPointsLedgerIDPromotionReporting{client: promotionsv1.NewPromotionReportingServiceClient(conn)}.Push(ctx, rec)
		},
		"putaway-task-validation": func(ctx context.Context) error {
			return carryPointsLedgerIDPutawayTaskValidation{client: warehousingv1.NewPutawayTaskValidationServiceClient(conn)}.Push(ctx, rec)
		},
		"software-license-query": func(ctx context.Context) error {
			return carryPointsLedgerIDSoftwareLicenseQuery{client: licensingv1.NewSoftwareLicenseQueryServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
