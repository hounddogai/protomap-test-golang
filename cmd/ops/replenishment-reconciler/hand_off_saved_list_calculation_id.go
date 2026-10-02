package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffSavedListCalculationID reads acme.cart.v1.SavedListCalculationService/ExplainSavedListCalculation and hands what it keeps to the sink of its kind.
func handOffSavedListCalculationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := cartv1.NewSavedListCalculationServiceClient(conn)
	resp, err := source.ExplainSavedListCalculation(ctx, &cartv1.ExplainSavedListCalculationRequest{Reason: "primary-hand-off-saved-list-calculation-id"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.SavedListCalculationService/ExplainSavedListCalculation: %w", err)
	}
	rec := handOffSavedListCalculationIDRecord{
		ReferenceID: text.Normalize(resp.GetOutcome().GetReferenceId()),
		Status:      text.Normalize(resp.GetResult().GetStatus()),
	}
	registry := map[string]handOffSavedListCalculationIDDestination{}
	for _, entry := range []struct {
		kind string
		sink handOffSavedListCalculationIDDestination
	}{
		{"merchandising-rule-approval", handOffSavedListCalculationIDMerchandisingRuleApproval{client: merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)}},
		{"placement-validation", handOffSavedListCalculationIDPlacementValidation{client: merchandisingv1.NewPlacementValidationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["merchandising-rule-approval"].Apply(ctx, rec)
}

// handOffSavedListCalculationIDDestination is where handOffSavedListCalculationID hands each record.
type handOffSavedListCalculationIDDestination interface {
	Apply(ctx context.Context, rec handOffSavedListCalculationIDRecord) error
}

// handOffSavedListCalculationIDRecord is what handOffSavedListCalculationID keeps of each ExplainSavedListCalculation response.
type handOffSavedListCalculationIDRecord struct {
	ReferenceID string
	Status      string
}

// handOffSavedListCalculationIDMerchandisingRuleApproval sends records to acme.merchandising.v1.MerchandisingRuleApprovalService.
type handOffSavedListCalculationIDMerchandisingRuleApproval struct {
	client merchandisingv1.MerchandisingRuleApprovalServiceClient
}

func (s handOffSavedListCalculationIDMerchandisingRuleApproval) Apply(ctx context.Context, rec handOffSavedListCalculationIDRecord) error {
	_, err := s.client.EscalateMerchandisingRule(ctx, &merchandisingv1.EscalateMerchandisingRuleRequest{MerchandisingRuleId: rec.Status})
	return err
}

// handOffSavedListCalculationIDPlacementValidation sends records to acme.merchandising.v1.PlacementValidationService.
type handOffSavedListCalculationIDPlacementValidation struct {
	client merchandisingv1.PlacementValidationServiceClient
}

func (s handOffSavedListCalculationIDPlacementValidation) Apply(ctx context.Context, rec handOffSavedListCalculationIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewPlacement, &merchandisingv1.PreviewPlacementRequest{Placement: &merchandisingv1.Placement{PlacementId: rec.Status}, Details: &merchandisingv1.PreviewPlacementRequest_Details{Locale: rec.ReferenceID}})
	return err
}
