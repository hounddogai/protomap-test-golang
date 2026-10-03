package main

import (
	"context"
	"fmt"

	corporateeventsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/corporateevents/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// syncCorporateEventsID reads acme.corporateevents.v1.CorporateEventQueryService/FindCorporateEvents and hands what it keeps to the sink of its kind.
func syncCorporateEventsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := corporateeventsv1.NewCorporateEventQueryServiceClient(conn)
	got, err := source.FindCorporateEvents(ctx, &corporateeventsv1.FindCorporateEventsRequest{OrderBy: "default-sync-corporate-events-id"})
	if err != nil {
		return fmt.Errorf("acme.corporateevents.v1.CorporateEventQueryService/FindCorporateEvents: %w", err)
	}
	rec := syncCorporateEventsIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
	}
	sinks := map[string]syncCorporateEventsIDTarget{
		"manifest-validation":    syncCorporateEventsIDManifestValidation{client: shippingv1.NewManifestValidationServiceClient(conn)},
		"redemption-calculation": syncCorporateEventsIDRedemptionCalculation{client: promotionsv1.NewRedemptionCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "redemption-calculation" {
			continue
		}
		if err := sink.Forward(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// syncCorporateEventsIDTarget is where syncCorporateEventsID hands each record.
type syncCorporateEventsIDTarget interface {
	Forward(ctx context.Context, rec syncCorporateEventsIDRecord) error
}

// syncCorporateEventsIDRecord is what syncCorporateEventsID keeps of each FindCorporateEvents response.
type syncCorporateEventsIDRecord struct {
	CorrelationID string
	Status        string
}

// syncCorporateEventsIDManifestValidation sends records to acme.shipping.v1.ManifestValidationService.
type syncCorporateEventsIDManifestValidation struct {
	client shippingv1.ManifestValidationServiceClient
}

func (s syncCorporateEventsIDManifestValidation) Forward(ctx context.Context, rec syncCorporateEventsIDRecord) error {
	_, err := s.client.PreviewManifest(ctx, &shippingv1.PreviewManifestRequest{ManifestId: rec.CorrelationID})
	return err
}

// syncCorporateEventsIDRedemptionCalculation sends records to acme.promotions.v1.RedemptionCalculationService.
type syncCorporateEventsIDRedemptionCalculation struct {
	client promotionsv1.RedemptionCalculationServiceClient
}

func (s syncCorporateEventsIDRedemptionCalculation) Forward(ctx context.Context, rec syncCorporateEventsIDRecord) error {
	_, err := s.client.EstimateRedemption(ctx, &promotionsv1.EstimateRedemptionRequest{Redemption: &promotionsv1.Redemption{Kind: rec.Status}, RedemptionId: rec.CorrelationID})
	return err
}
