package main

import (
	"context"
	"fmt"
	"log/slog"

	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffPriceOverrideWorkflowDescription reads acme.pricing.v1.PriceOverrideWorkflowService/StartPriceOverrideWorkflow and hands what it keeps to the sink of its kind.
func handOffPriceOverrideWorkflowDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := pricingv1.NewPriceOverrideWorkflowServiceClient(conn)
	reply, err := origin.StartPriceOverrideWorkflow(ctx, &pricingv1.StartPriceOverrideWorkflowRequest{PriceOverrideId: "main-hand-off-price-override-workflow-description"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.PriceOverrideWorkflowService/StartPriceOverrideWorkflow: %w", err)
	}
	record := handOffPriceOverrideWorkflowDescriptionRecord{
		Description:     text.Normalize(reply.GetPriceOverride().GetDescription()),
		CorrelationID:   reply.GetResult().GetCorrelationId(),
		PriceOverrideID: reply.GetPriceOverride().GetPriceOverrideId(),
	}
	return dispatchHandOffPriceOverrideWorkflowDescription(ctx, "currency-rate-lifecycle", record, conn)
}

// handOffPriceOverrideWorkflowDescriptionTarget is where handOffPriceOverrideWorkflowDescription hands each record.
type handOffPriceOverrideWorkflowDescriptionTarget interface {
	Push(ctx context.Context, rec handOffPriceOverrideWorkflowDescriptionRecord) error
}

// handOffPriceOverrideWorkflowDescriptionRecord is what handOffPriceOverrideWorkflowDescription keeps of each StartPriceOverrideWorkflow response.
type handOffPriceOverrideWorkflowDescriptionRecord struct {
	Description     string
	CorrelationID   string
	PriceOverrideID string
}

// handOffPriceOverrideWorkflowDescriptionParcelCalculation passes records to acme.shipping.v1.ParcelCalculationService.
type handOffPriceOverrideWorkflowDescriptionParcelCalculation struct {
	client shippingv1.ParcelCalculationServiceClient
}

func (s handOffPriceOverrideWorkflowDescriptionParcelCalculation) Push(ctx context.Context, rec handOffPriceOverrideWorkflowDescriptionRecord) error {
	_, err := s.client.RecalculateParcels(ctx, &shippingv1.RecalculateParcelsRequest{Parcel: &shippingv1.Parcel{Name: rec.CorrelationID}, Details: &shippingv1.RecalculateParcelsRequest_Details{CurrencyCode: rec.Description}, Reason: rec.PriceOverrideID})
	return err
}

// handOffPriceOverrideWorkflowDescriptionCurrencyRateLifecycle sends records to acme.pricing.v1.CurrencyRateLifecycleService.
type handOffPriceOverrideWorkflowDescriptionCurrencyRateLifecycle struct {
	client pricingv1.CurrencyRateLifecycleServiceClient
}

func (s handOffPriceOverrideWorkflowDescriptionCurrencyRateLifecycle) Push(ctx context.Context, rec handOffPriceOverrideWorkflowDescriptionRecord) error {
	_, err := s.client.RenewCurrencyRate(ctx, &pricingv1.RenewCurrencyRateRequest{Details: &pricingv1.RenewCurrencyRateRequest_Details{ReasonCode: rec.CorrelationID}, CurrencyRateId: rec.PriceOverrideID})
	return err
}

// handOffPriceOverrideWorkflowDescriptionShipment passes records to acme.shipping.v1.ShipmentService.
type handOffPriceOverrideWorkflowDescriptionShipment struct {
	client shippingv1.ShipmentServiceClient
}

func (s handOffPriceOverrideWorkflowDescriptionShipment) Push(ctx context.Context, rec handOffPriceOverrideWorkflowDescriptionRecord) error {
	_, err := s.client.UpdateShipment(ctx, &shippingv1.UpdateShipmentRequest{Shipment: &shippingv1.Shipment{ShipmentId: rec.Description}})
	return err
}

// handOffPriceOverrideWorkflowDescriptionLogOnly only logs, for kinds no service takes yet.
type handOffPriceOverrideWorkflowDescriptionLogOnly struct{}

func (handOffPriceOverrideWorkflowDescriptionLogOnly) Push(ctx context.Context, rec handOffPriceOverrideWorkflowDescriptionRecord) error {
	slog.InfoContext(ctx, "no sink for record", "description", rec.Description)
	return nil
}

// dispatchHandOffPriceOverrideWorkflowDescription picks the writer of a kind and runs it.
func dispatchHandOffPriceOverrideWorkflowDescription(ctx context.Context, kind string, rec handOffPriceOverrideWorkflowDescriptionRecord, conn grpc.ClientConnInterface) error {
	write := handOffPriceOverrideWorkflowDescriptionLogOnly{}.Push
	switch kind {
	case "parcel-calculation":
		write = handOffPriceOverrideWorkflowDescriptionParcelCalculation{client: shippingv1.NewParcelCalculationServiceClient(conn)}.Push
	case "currency-rate-lifecycle":
		write = handOffPriceOverrideWorkflowDescriptionCurrencyRateLifecycle{client: pricingv1.NewCurrencyRateLifecycleServiceClient(conn)}.Push
	case "shipment":
		write = handOffPriceOverrideWorkflowDescriptionShipment{client: shippingv1.NewShipmentServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
