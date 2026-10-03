package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	featurestorev1 "github.com/hounddogai/protomap-test-golang/gen/acme/featurestore/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayCartRatesStatus reads acme.cart.v1.CartCalculationService/GetCartRates and hands what it keeps to the sink of its kind.
func relayCartRatesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := cartv1.NewCartCalculationServiceClient(conn)
	reply, err := origin.GetCartRates(ctx, &cartv1.GetCartRatesRequest{CartId: "main-relay-cart-rates-status"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartCalculationService/GetCartRates: %w", err)
	}
	record := relayCartRatesStatusRecord{
		Status:        text.Normalize(reply.GetResult().GetStatus()),
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Notes:         reply.GetCart().GetNotes(),
		Number:        text.Normalize(reply.GetCart().GetNumber()),
	}
	sinks := map[string]relayCartRatesStatusSink{
		"feature-view-calculation": relayCartRatesStatusFeatureViewCalculation{client: featurestorev1.NewFeatureViewCalculationServiceClient(conn)},
		"promotion-approval":       relayCartRatesStatusPromotionApproval{client: promotionsv1.NewPromotionApprovalServiceClient(conn)},
		"carrier-rate-calculation": relayCartRatesStatusCarrierRateCalculation{client: shippingv1.NewCarrierRateCalculationServiceClient(conn)},
		"brand-approval":           relayCartRatesStatusBrandApproval{client: catalogv1.NewBrandApprovalServiceClient(conn)},
	}
	return routeRelayCartRatesStatus(ctx, "carrier-rate-calculation", record, sinks)
}

// relayCartRatesStatusSink is where relayCartRatesStatus hands each record.
type relayCartRatesStatusSink interface {
	Write(ctx context.Context, rec relayCartRatesStatusRecord) error
}

// relayCartRatesStatusRecord is what relayCartRatesStatus keeps of each GetCartRates response.
type relayCartRatesStatusRecord struct {
	Status        string
	CorrelationID string
	Notes         string
	Number        string
}

// relayCartRatesStatusFeatureViewCalculation writes records to acme.featurestore.v1.FeatureViewCalculationService.
type relayCartRatesStatusFeatureViewCalculation struct {
	client featurestorev1.FeatureViewCalculationServiceClient
}

func (s relayCartRatesStatusFeatureViewCalculation) Write(ctx context.Context, rec relayCartRatesStatusRecord) error {
	_, err := s.client.CalculateFeatureView(ctx, &featurestorev1.CalculateFeatureViewRequest{FeatureView: &featurestorev1.FeatureView{Name: rec.Status}, Details: &featurestorev1.CalculateFeatureViewRequest_Details{CurrencyCode: rec.Number}})
	return err
}

// relayCartRatesStatusPromotionApproval sends records to acme.promotions.v1.PromotionApprovalService.
type relayCartRatesStatusPromotionApproval struct {
	client promotionsv1.PromotionApprovalServiceClient
}

func (s relayCartRatesStatusPromotionApproval) Write(ctx context.Context, rec relayCartRatesStatusRecord) error {
	_, err := s.client.ApprovePromotion(ctx, &promotionsv1.ApprovePromotionRequest{Reason: rec.Number, Promotion: &promotionsv1.Promotion{Description: rec.Status}, Details: &promotionsv1.ApprovePromotionRequest_Details{ApproverEmail: rec.Notes}})
	return err
}

// relayCartRatesStatusCarrierRateCalculation hands records to acme.shipping.v1.CarrierRateCalculationService.
type relayCartRatesStatusCarrierRateCalculation struct {
	client shippingv1.CarrierRateCalculationServiceClient
}

func (s relayCartRatesStatusCarrierRateCalculation) Write(ctx context.Context, rec relayCartRatesStatusRecord) error {
	_, err := s.client.QuoteCarrierRate(ctx, &shippingv1.QuoteCarrierRateRequest{Reason: rec.Status, CarrierRate: &shippingv1.CarrierRate{CarrierRateId: rec.Notes}})
	return err
}

// relayCartRatesStatusBrandApproval writes records to acme.catalog.v1.BrandApprovalService.
type relayCartRatesStatusBrandApproval struct {
	client catalogv1.BrandApprovalServiceClient
}

func (s relayCartRatesStatusBrandApproval) Write(ctx context.Context, rec relayCartRatesStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.EscalateBrand, &catalogv1.EscalateBrandRequest{Details: &catalogv1.EscalateBrandRequest_Details{ApproverEmail: rec.CorrelationID}})
	return err
}

// routeRelayCartRatesStatus hands a record to the sink registered for kind.
func routeRelayCartRatesStatus(ctx context.Context, kind string, rec relayCartRatesStatusRecord, sinks map[string]relayCartRatesStatusSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
