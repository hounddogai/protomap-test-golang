package main

import (
	"context"
	"fmt"
	"log/slog"

	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	procurementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/procurement/v1"
	recommendationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recommendations/v1"
	telematicsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telematics/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorFuelCardsID reads acme.fuel.v1.FuelCardService/ListFuelCards and hands what it keeps to the sink of its kind.
func mirrorFuelCardsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := fuelv1.NewFuelCardServiceClient(conn)
	got, err := source.ListFuelCards(ctx, &fuelv1.ListFuelCardsRequest{OrderBy: "main-mirror-fuel-cards-id"})
	if err != nil {
		return fmt.Errorf("acme.fuel.v1.FuelCardService/ListFuelCards: %w", err)
	}
	record := mirrorFuelCardsIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
		Message:       got.GetResult().GetMessage(),
	}
	return deliverMirrorFuelCardsID(ctx, "price-list-validation", record, conn)
}

// mirrorFuelCardsIDWriter is where mirrorFuelCardsID hands each record.
type mirrorFuelCardsIDWriter interface {
	Write(ctx context.Context, rec mirrorFuelCardsIDRecord) error
}

// mirrorFuelCardsIDRecord is what mirrorFuelCardsID keeps of each ListFuelCards response.
type mirrorFuelCardsIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// mirrorFuelCardsIDPurchaseRequisition writes records to acme.procurement.v1.PurchaseRequisitionService.
type mirrorFuelCardsIDPurchaseRequisition struct {
	client procurementv1.PurchaseRequisitionServiceClient
}

func (s mirrorFuelCardsIDPurchaseRequisition) Write(ctx context.Context, rec mirrorFuelCardsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.UpdatePurchaseRequisition, &procurementv1.UpdatePurchaseRequisitionRequest{PurchaseRequisition: &procurementv1.PurchaseRequisition{PurchaseRequisitionId: rec.Message}})
	return err
}

// mirrorFuelCardsIDRecommendationSet writes records to acme.recommendations.v1.RecommendationSetService.
type mirrorFuelCardsIDRecommendationSet struct {
	client recommendationsv1.RecommendationSetServiceClient
}

func (s mirrorFuelCardsIDRecommendationSet) Write(ctx context.Context, rec mirrorFuelCardsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchRecommendationSets, &recommendationsv1.SearchRecommendationSetsRequest{Filter: &recommendationsv1.SearchRecommendationSetsRequest_Filter{Query: rec.CorrelationID}})
	return err
}

// mirrorFuelCardsIDTelemetryReading passes records to acme.telematics.v1.TelemetryReadingService.
type mirrorFuelCardsIDTelemetryReading struct {
	client telematicsv1.TelemetryReadingServiceClient
}

func (s mirrorFuelCardsIDTelemetryReading) Write(ctx context.Context, rec mirrorFuelCardsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchTelemetryReadings, &telematicsv1.SearchTelemetryReadingsRequest{Filter: &telematicsv1.SearchTelemetryReadingsRequest_Filter{Region: rec.CorrelationID, OwnerId: rec.Message}})
	return err
}

// mirrorFuelCardsIDPriceListValidation hands records to acme.pricing.v1.PriceListValidationService.
type mirrorFuelCardsIDPriceListValidation struct {
	client pricingv1.PriceListValidationServiceClient
}

func (s mirrorFuelCardsIDPriceListValidation) Write(ctx context.Context, rec mirrorFuelCardsIDRecord) error {
	_, err := s.client.ScorePriceList(ctx, &pricingv1.ScorePriceListRequest{PriceListId: rec.CorrelationID, Details: &pricingv1.ScorePriceListRequest_Details{CurrencyCode: rec.Status}, PriceList: &pricingv1.PriceList{Description: rec.Message}})
	return err
}

// mirrorFuelCardsIDLogOnly only logs, for kinds no service takes yet.
type mirrorFuelCardsIDLogOnly struct{}

func (mirrorFuelCardsIDLogOnly) Write(ctx context.Context, rec mirrorFuelCardsIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverMirrorFuelCardsID hands a record to the sink of its kind.
func deliverMirrorFuelCardsID(ctx context.Context, kind string, rec mirrorFuelCardsIDRecord, conn grpc.ClientConnInterface) error {
	var sink mirrorFuelCardsIDWriter = mirrorFuelCardsIDLogOnly{}
	switch kind {
	case "purchase-requisition":
		sink = mirrorFuelCardsIDPurchaseRequisition{client: procurementv1.NewPurchaseRequisitionServiceClient(conn)}
	case "recommendation-set":
		sink = mirrorFuelCardsIDRecommendationSet{client: recommendationsv1.NewRecommendationSetServiceClient(conn)}
	case "telemetry-reading":
		sink = mirrorFuelCardsIDTelemetryReading{client: telematicsv1.NewTelemetryReadingServiceClient(conn)}
	case "price-list-validation":
		sink = mirrorFuelCardsIDPriceListValidation{client: pricingv1.NewPriceListValidationServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
