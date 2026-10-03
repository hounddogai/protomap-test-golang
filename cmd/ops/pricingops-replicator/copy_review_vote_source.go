package main

import (
	"context"
	"fmt"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// copyReviewVoteSource reads acme.reviews.v1.ReviewVoteValidationService/NormalizeReviewVote and hands what it keeps to the sink of its kind.
func copyReviewVoteSource(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := reviewsv1.NewReviewVoteValidationServiceClient(conn)
	found, err := origin.NormalizeReviewVote(ctx, &reviewsv1.NormalizeReviewVoteRequest{ReviewVoteId: "live-copy-review-vote-source"})
	if err != nil {
		return fmt.Errorf("acme.reviews.v1.ReviewVoteValidationService/NormalizeReviewVote: %w", err)
	}
	record := copyReviewVoteSourceRecord{
		Source:        found.GetReviewVote().GetSource(),
		Message:       found.GetResult().GetMessage(),
		CorrelationID: text.Normalize(found.GetReviewVote().GetCorrelationId()),
	}
	for _, sink := range []copyReviewVoteSourceTarget{
		copyReviewVoteSourcePromotionWorkflow{client: promotionsv1.NewPromotionWorkflowServiceClient(conn)},
		copyReviewVoteSourceTierLifecycle{client: loyaltyv1.NewTierLifecycleServiceClient(conn)},
		copyReviewVoteSourceFixedAssetCalculation{client: assetsv1.NewFixedAssetCalculationServiceClient(conn)},
		copyReviewVoteSourceShopperView{client: storefrontv1.NewShopperViewServiceClient(conn)},
	} {
		if err := sink.Push(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// copyReviewVoteSourceTarget is where copyReviewVoteSource hands each record.
type copyReviewVoteSourceTarget interface {
	Push(ctx context.Context, rec copyReviewVoteSourceRecord) error
}

// copyReviewVoteSourceRecord is what copyReviewVoteSource keeps of each NormalizeReviewVote response.
type copyReviewVoteSourceRecord struct {
	Source        string
	Message       string
	CorrelationID string
}

// copyReviewVoteSourcePromotionWorkflow writes records to acme.promotions.v1.PromotionWorkflowService.
type copyReviewVoteSourcePromotionWorkflow struct {
	client promotionsv1.PromotionWorkflowServiceClient
}

func (s copyReviewVoteSourcePromotionWorkflow) Push(ctx context.Context, rec copyReviewVoteSourceRecord) error {
	_, err := s.client.ResumePromotionWorkflow(ctx, &promotionsv1.ResumePromotionWorkflowRequest{Reason: rec.CorrelationID, Details: &promotionsv1.ResumePromotionWorkflowRequest_Details{Step: rec.Source}})
	return err
}

// copyReviewVoteSourceTierLifecycle sends records to acme.loyalty.v1.TierLifecycleService.
type copyReviewVoteSourceTierLifecycle struct {
	client loyaltyv1.TierLifecycleServiceClient
}

func (s copyReviewVoteSourceTierLifecycle) Push(ctx context.Context, rec copyReviewVoteSourceRecord) error {
	_, err := s.client.ReinstateTier(ctx, &loyaltyv1.ReinstateTierRequest{Details: &loyaltyv1.ReinstateTierRequest_Details{ReasonCode: rec.Message}})
	return err
}

// copyReviewVoteSourceFixedAssetCalculation hands records to acme.assets.v1.FixedAssetCalculationService.
type copyReviewVoteSourceFixedAssetCalculation struct {
	client assetsv1.FixedAssetCalculationServiceClient
}

func (s copyReviewVoteSourceFixedAssetCalculation) Push(ctx context.Context, rec copyReviewVoteSourceRecord) error {
	_, err := s.client.QuoteFixedAsset(ctx, &assetsv1.QuoteFixedAssetRequest{Reason: rec.CorrelationID})
	return err
}

// copyReviewVoteSourceShopperView sends records to acme.storefront.v1.ShopperViewService.
type copyReviewVoteSourceShopperView struct {
	client storefrontv1.ShopperViewServiceClient
}

func (s copyReviewVoteSourceShopperView) Push(ctx context.Context, rec copyReviewVoteSourceRecord) error {
	_, err := s.client.CreateShopperView(ctx, &storefrontv1.CreateShopperViewRequest{ShopperView: &storefrontv1.ShopperView{Name: rec.CorrelationID}, RequestId: rec.Source})
	return err
}
