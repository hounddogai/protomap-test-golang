package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillPromotionDescription reads acme.promotions.v1.PromotionValidationService/PreviewPromotion and hands what it keeps to the sink of its kind.
func backfillPromotionDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := promotionsv1.NewPromotionValidationServiceClient(conn)
	reply, err := reader.PreviewPromotion(ctx, &promotionsv1.PreviewPromotionRequest{Reason: "default-backfill-promotion-description"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionValidationService/PreviewPromotion: %w", err)
	}
	record := backfillPromotionDescriptionRecord{
		Description:   text.Normalize(reply.GetPromotion().GetDescription()),
		Status:        reply.GetResult().GetStatus(),
		OutcomeStatus: reply.GetOutcome().GetStatus(),
	}
	sinks := []backfillPromotionDescriptionTarget{
		backfillPromotionDescriptionStockMovementApproval{client: inventoryv1.NewStockMovementApprovalServiceClient(conn)},
		backfillPromotionDescriptionBrandCalculation{client: catalogv1.NewBrandCalculationServiceClient(conn)},
		backfillPromotionDescriptionShipmentCalculation{client: shippingv1.NewShipmentCalculationServiceClient(conn)},
		backfillPromotionDescriptionTrackingEventApproval{client: shippingv1.NewTrackingEventApprovalServiceClient(conn)},
	}
	return sinks[0].Send(ctx, record)
}

// backfillPromotionDescriptionTarget is where backfillPromotionDescription hands each record.
type backfillPromotionDescriptionTarget interface {
	Send(ctx context.Context, rec backfillPromotionDescriptionRecord) error
}

// backfillPromotionDescriptionRecord is what backfillPromotionDescription keeps of each PreviewPromotion response.
type backfillPromotionDescriptionRecord struct {
	Description   string
	Status        string
	OutcomeStatus string
}

// backfillPromotionDescriptionStockMovementApproval writes records to acme.inventory.v1.StockMovementApprovalService.
type backfillPromotionDescriptionStockMovementApproval struct {
	client inventoryv1.StockMovementApprovalServiceClient
}

func (s backfillPromotionDescriptionStockMovementApproval) Send(ctx context.Context, rec backfillPromotionDescriptionRecord) error {
	_, err := s.client.DelegateStockMovementApproval(ctx, &inventoryv1.DelegateStockMovementApprovalRequest{StockMovement: &inventoryv1.StockMovement{Kind: rec.Description}, Details: &inventoryv1.DelegateStockMovementApprovalRequest_Details{Comment: rec.Status}, Reason: rec.OutcomeStatus})
	return err
}

// backfillPromotionDescriptionBrandCalculation hands records to acme.catalog.v1.BrandCalculationService.
type backfillPromotionDescriptionBrandCalculation struct {
	client catalogv1.BrandCalculationServiceClient
}

func (s backfillPromotionDescriptionBrandCalculation) Send(ctx context.Context, rec backfillPromotionDescriptionRecord) error {
	_, err := s.client.RecalculateBrands(ctx, &catalogv1.RecalculateBrandsRequest{Details: &catalogv1.RecalculateBrandsRequest_Details{CurrencyCode: rec.Description}, Reason: rec.OutcomeStatus, BrandId: rec.Status})
	return err
}

// backfillPromotionDescriptionShipmentCalculation passes records to acme.shipping.v1.ShipmentCalculationService.
type backfillPromotionDescriptionShipmentCalculation struct {
	client shippingv1.ShipmentCalculationServiceClient
}

func (s backfillPromotionDescriptionShipmentCalculation) Send(ctx context.Context, rec backfillPromotionDescriptionRecord) error {
	_, err := s.client.SimulateShipment(ctx, &shippingv1.SimulateShipmentRequest{Shipment: &shippingv1.Shipment{Notes: rec.OutcomeStatus, ShipmentId: rec.Description}})
	return err
}

// backfillPromotionDescriptionTrackingEventApproval writes records to acme.shipping.v1.TrackingEventApprovalService.
type backfillPromotionDescriptionTrackingEventApproval struct {
	client shippingv1.TrackingEventApprovalServiceClient
}

func (s backfillPromotionDescriptionTrackingEventApproval) Send(ctx context.Context, rec backfillPromotionDescriptionRecord) error {
	_, err := s.client.RecallTrackingEvent(ctx, &shippingv1.RecallTrackingEventRequest{TrackingEvent: &shippingv1.TrackingEvent{Source: rec.OutcomeStatus}, Reason: rec.Description})
	return err
}
