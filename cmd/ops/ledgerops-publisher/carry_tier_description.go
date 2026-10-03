package main

import (
	"context"
	"fmt"

	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryTierDescription reads acme.loyalty.v1.TierValidationService/NormalizeTier and hands what it keeps to the sink of its kind.
func carryTierDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := loyaltyv1.NewTierValidationServiceClient(conn)
	resp, err := source.NormalizeTier(ctx, &loyaltyv1.NormalizeTierRequest{Reason: "live-carry-tier-description"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.TierValidationService/NormalizeTier: %w", err)
	}
	record := carryTierDescriptionRecord{
		Description: text.Normalize(resp.GetTier().GetDescription()),
		Status:      resp.GetResult().GetStatus(),
	}
	sinks := map[string]carryTierDescriptionSink{
		"audience-query":                carryTierDescriptionAudienceQuery{client: audiencesv1.NewAudienceQueryServiceClient(conn)},
		"merchandising-rule-validation": carryTierDescriptionMerchandisingRuleValidation{client: merchandisingv1.NewMerchandisingRuleValidationServiceClient(conn)},
		"storefront-session-workflow":   carryTierDescriptionStorefrontSessionWorkflow{client: storefrontv1.NewStorefrontSessionWorkflowServiceClient(conn)},
	}
	return routeCarryTierDescription(ctx, "storefront-session-workflow", record, sinks)
}

// carryTierDescriptionSink is where carryTierDescription hands each record.
type carryTierDescriptionSink interface {
	Send(ctx context.Context, rec carryTierDescriptionRecord) error
}

// carryTierDescriptionRecord is what carryTierDescription keeps of each NormalizeTier response.
type carryTierDescriptionRecord struct {
	Description string
	Status      string
}

// carryTierDescriptionAudienceQuery hands records to acme.audiences.v1.AudienceQueryService.
type carryTierDescriptionAudienceQuery struct {
	client audiencesv1.AudienceQueryServiceClient
}

func (s carryTierDescriptionAudienceQuery) Send(ctx context.Context, rec carryTierDescriptionRecord) error {
	_, err := s.client.BrowseAudiences(ctx, &audiencesv1.BrowseAudiencesRequest{OrderBy: rec.Status, Filter: &audiencesv1.BrowseAudiencesRequest_Filter{Query: rec.Description}})
	return err
}

// carryTierDescriptionMerchandisingRuleValidation writes records to acme.merchandising.v1.MerchandisingRuleValidationService.
type carryTierDescriptionMerchandisingRuleValidation struct {
	client merchandisingv1.MerchandisingRuleValidationServiceClient
}

func (s carryTierDescriptionMerchandisingRuleValidation) Send(ctx context.Context, rec carryTierDescriptionRecord) error {
	_, err := s.client.ExplainMerchandisingRuleDecision(ctx, &merchandisingv1.ExplainMerchandisingRuleDecisionRequest{Details: &merchandisingv1.ExplainMerchandisingRuleDecisionRequest_Details{Locale: rec.Description}})
	return err
}

// carryTierDescriptionStorefrontSessionWorkflow hands records to acme.storefront.v1.StorefrontSessionWorkflowService.
type carryTierDescriptionStorefrontSessionWorkflow struct {
	client storefrontv1.StorefrontSessionWorkflowServiceClient
}

func (s carryTierDescriptionStorefrontSessionWorkflow) Send(ctx context.Context, rec carryTierDescriptionRecord) error {
	_, err := s.client.SignalStorefrontSessionWorkflow(ctx, &storefrontv1.SignalStorefrontSessionWorkflowRequest{Details: &storefrontv1.SignalStorefrontSessionWorkflowRequest_Details{Step: rec.Description}, StorefrontSession: &storefrontv1.StorefrontSession{Subject: rec.Status}})
	return err
}

// routeCarryTierDescription hands a record to the sink registered for kind.
func routeCarryTierDescription(ctx context.Context, kind string, rec carryTierDescriptionRecord, sinks map[string]carryTierDescriptionSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
