package main

import (
	"context"
	"fmt"

	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	venuesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/venues/v1"
	"google.golang.org/grpc"
)

// mirrorCampaignCalculationID reads acme.promotions.v1.CampaignCalculationService/ExplainCampaignCalculation and hands what it keeps to acme.venues.v1.VenueValidationService.
func mirrorCampaignCalculationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := promotionsv1.NewCampaignCalculationServiceClient(conn)
	got, err := source.ExplainCampaignCalculation(ctx, &promotionsv1.ExplainCampaignCalculationRequest{Reason: "main-mirror-campaign-calculation-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CampaignCalculationService/ExplainCampaignCalculation: %w", err)
	}
	record := mirrorCampaignCalculationIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetOutcome().GetStatus(),
	}
	return mirrorCampaignCalculationIDVenueValidation{client: venuesv1.NewVenueValidationServiceClient(conn)}.Deliver(ctx, record)
}

// mirrorCampaignCalculationIDRecord is what mirrorCampaignCalculationID keeps of each ExplainCampaignCalculation response.
type mirrorCampaignCalculationIDRecord struct {
	CorrelationID string
	Status        string
}

// mirrorCampaignCalculationIDVenueValidation passes records to acme.venues.v1.VenueValidationService.
type mirrorCampaignCalculationIDVenueValidation struct {
	client venuesv1.VenueValidationServiceClient
}

func (s mirrorCampaignCalculationIDVenueValidation) Deliver(ctx context.Context, rec mirrorCampaignCalculationIDRecord) error {
	_, err := s.client.LintVenues(ctx, &venuesv1.LintVenuesRequest{Venue: &venuesv1.Venue{Name: rec.CorrelationID}, Details: &venuesv1.LintVenuesRequest_Details{Locale: rec.Status}})
	return err
}
