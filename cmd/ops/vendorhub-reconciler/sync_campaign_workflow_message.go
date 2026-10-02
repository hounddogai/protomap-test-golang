package main

import (
	"context"
	"fmt"

	bankingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/banking/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	venuesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/venues/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncCampaignWorkflowMessage reads acme.promotions.v1.CampaignWorkflowService/SignalCampaignWorkflow and hands what it keeps to the sink of its kind.
func syncCampaignWorkflowMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := promotionsv1.NewCampaignWorkflowServiceClient(conn)
	resp, err := source.SignalCampaignWorkflow(ctx, &promotionsv1.SignalCampaignWorkflowRequest{CampaignId: "default-sync-campaign-workflow-message"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CampaignWorkflowService/SignalCampaignWorkflow: %w", err)
	}
	row := syncCampaignWorkflowMessageRecord{
		Message:       text.Normalize(resp.GetOutcome().GetMessage()),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	sinks := map[string]syncCampaignWorkflowMessageTarget{
		"bank-account":                 syncCampaignWorkflowMessageBankAccount{client: bankingv1.NewBankAccountServiceClient(conn)},
		"venue-validation":             syncCampaignWorkflowMessageVenueValidation{client: venuesv1.NewVenueValidationServiceClient(conn)},
		"review-moderation-validation": syncCampaignWorkflowMessageReviewModerationValidation{client: reviewsv1.NewReviewModerationValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "bank-account" {
			continue
		}
		if err := sink.Send(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// syncCampaignWorkflowMessageTarget is where syncCampaignWorkflowMessage hands each record.
type syncCampaignWorkflowMessageTarget interface {
	Send(ctx context.Context, rec syncCampaignWorkflowMessageRecord) error
}

// syncCampaignWorkflowMessageRecord is what syncCampaignWorkflowMessage keeps of each SignalCampaignWorkflow response.
type syncCampaignWorkflowMessageRecord struct {
	Message       string
	CorrelationID string
}

// syncCampaignWorkflowMessageBankAccount hands records to acme.banking.v1.BankAccountService.
type syncCampaignWorkflowMessageBankAccount struct {
	client bankingv1.BankAccountServiceClient
}

func (s syncCampaignWorkflowMessageBankAccount) Send(ctx context.Context, rec syncCampaignWorkflowMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.DeleteBankAccount, &bankingv1.DeleteBankAccountRequest{Reason: rec.CorrelationID})
	return err
}

// syncCampaignWorkflowMessageVenueValidation sends records to acme.venues.v1.VenueValidationService.
type syncCampaignWorkflowMessageVenueValidation struct {
	client venuesv1.VenueValidationServiceClient
}

func (s syncCampaignWorkflowMessageVenueValidation) Send(ctx context.Context, rec syncCampaignWorkflowMessageRecord) error {
	_, err := s.client.ScoreVenue(ctx, &venuesv1.ScoreVenueRequest{Details: &venuesv1.ScoreVenueRequest_Details{CurrencyCode: rec.Message}, Venue: &venuesv1.Venue{VenueId: rec.CorrelationID}})
	return err
}

// syncCampaignWorkflowMessageReviewModerationValidation writes records to acme.reviews.v1.ReviewModerationValidationService.
type syncCampaignWorkflowMessageReviewModerationValidation struct {
	client reviewsv1.ReviewModerationValidationServiceClient
}

func (s syncCampaignWorkflowMessageReviewModerationValidation) Send(ctx context.Context, rec syncCampaignWorkflowMessageRecord) error {
	_, err := s.client.ValidateReviewModeration(ctx, &reviewsv1.ValidateReviewModerationRequest{Details: &reviewsv1.ValidateReviewModerationRequest_Details{Locale: rec.Message}, ReviewModeration: &reviewsv1.ReviewModeration{ReviewModerationId: rec.CorrelationID}})
	return err
}
