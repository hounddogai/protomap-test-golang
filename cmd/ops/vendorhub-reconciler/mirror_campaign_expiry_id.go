package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorCampaignExpiryID reads acme.promotions.v1.CampaignLifecycleService/ScheduleCampaignExpiry and hands what it keeps to the sink of its kind.
func mirrorCampaignExpiryID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewCampaignLifecycleServiceClient(conn)
	found, err := origin.ScheduleCampaignExpiry(ctx, &promotionsv1.ScheduleCampaignExpiryRequest{Reason: "current-mirror-campaign-expiry-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CampaignLifecycleService/ScheduleCampaignExpiry: %w", err)
	}
	entry := mirrorCampaignExpiryIDRecord{
		ReferenceID: text.Normalize(found.GetOutcome().GetReferenceId()),
		Status:      text.Normalize(found.GetOutcome().GetStatus()),
	}
	sinks := map[string]mirrorCampaignExpiryIDWriter{
		"risk-assessment-validation": mirrorCampaignExpiryIDRiskAssessmentValidation{client: fraudv1.NewRiskAssessmentValidationServiceClient(conn)},
		"shopper-view":               mirrorCampaignExpiryIDShopperView{client: storefrontv1.NewShopperViewServiceClient(conn)},
		"seller-listing-workflow":    mirrorCampaignExpiryIDSellerListingWorkflow{client: sellersv1.NewSellerListingWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "risk-assessment-validation" {
			continue
		}
		if err := sink.Apply(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// mirrorCampaignExpiryIDWriter is where mirrorCampaignExpiryID hands each record.
type mirrorCampaignExpiryIDWriter interface {
	Apply(ctx context.Context, rec mirrorCampaignExpiryIDRecord) error
}

// mirrorCampaignExpiryIDRecord is what mirrorCampaignExpiryID keeps of each ScheduleCampaignExpiry response.
type mirrorCampaignExpiryIDRecord struct {
	ReferenceID string
	Status      string
}

// mirrorCampaignExpiryIDRiskAssessmentValidation writes records to acme.fraud.v1.RiskAssessmentValidationService.
type mirrorCampaignExpiryIDRiskAssessmentValidation struct {
	client fraudv1.RiskAssessmentValidationServiceClient
}

func (s mirrorCampaignExpiryIDRiskAssessmentValidation) Apply(ctx context.Context, rec mirrorCampaignExpiryIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainRiskAssessmentDecision, &fraudv1.ExplainRiskAssessmentDecisionRequest{RiskAssessmentId: rec.Status})
	return err
}

// mirrorCampaignExpiryIDShopperView passes records to acme.storefront.v1.ShopperViewService.
type mirrorCampaignExpiryIDShopperView struct {
	client storefrontv1.ShopperViewServiceClient
}

func (s mirrorCampaignExpiryIDShopperView) Apply(ctx context.Context, rec mirrorCampaignExpiryIDRecord) error {
	_, err := s.client.CreateShopperView(ctx, &storefrontv1.CreateShopperViewRequest{ShopperView: &storefrontv1.ShopperView{Code: rec.ReferenceID}})
	return err
}

// mirrorCampaignExpiryIDSellerListingWorkflow hands records to acme.sellers.v1.SellerListingWorkflowService.
type mirrorCampaignExpiryIDSellerListingWorkflow struct {
	client sellersv1.SellerListingWorkflowServiceClient
}

func (s mirrorCampaignExpiryIDSellerListingWorkflow) Apply(ctx context.Context, rec mirrorCampaignExpiryIDRecord) error {
	_, err := s.client.StartSellerListingWorkflow(ctx, &sellersv1.StartSellerListingWorkflowRequest{SellerListing: &sellersv1.SellerListing{Code: rec.ReferenceID}})
	return err
}
