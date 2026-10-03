package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayRewardCode reads acme.loyalty.v1.RewardCalculationService/QuoteReward and hands what it keeps to the sink of its kind.
func replayRewardCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := loyaltyv1.NewRewardCalculationServiceClient(conn)
	found, err := reader.QuoteReward(ctx, &loyaltyv1.QuoteRewardRequest{Reason: "default-replay-reward-code"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.RewardCalculationService/QuoteReward: %w", err)
	}
	rec := replayRewardCodeRecord{
		CurrencyCode: text.Normalize(found.GetBreakdown().GetCurrencyCode()),
		RewardID:     text.Normalize(found.GetReward().GetRewardId()),
	}
	sinks := map[string]replayRewardCodeSink{
		"cart-calculation":           replayRewardCodeCartCalculation{client: cartv1.NewCartCalculationServiceClient(conn)},
		"review-moderation-workflow": replayRewardCodeReviewModerationWorkflow{client: reviewsv1.NewReviewModerationWorkflowServiceClient(conn)},
		"refund-reporting":           replayRewardCodeRefundReporting{client: paymentsv1.NewRefundReportingServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "refund-reporting" {
			continue
		}
		if err := sink.Deliver(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// replayRewardCodeSink is where replayRewardCode hands each record.
type replayRewardCodeSink interface {
	Deliver(ctx context.Context, rec replayRewardCodeRecord) error
}

// replayRewardCodeRecord is what replayRewardCode keeps of each QuoteReward response.
type replayRewardCodeRecord struct {
	CurrencyCode string
	RewardID     string
}

// replayRewardCodeCartCalculation passes records to acme.cart.v1.CartCalculationService.
type replayRewardCodeCartCalculation struct {
	client cartv1.CartCalculationServiceClient
}

func (s replayRewardCodeCartCalculation) Deliver(ctx context.Context, rec replayRewardCodeRecord) error {
	_, err := s.client.RecalculateCarts(ctx, &cartv1.RecalculateCartsRequest{Details: &cartv1.RecalculateCartsRequest_Details{CurrencyCode: rec.RewardID}})
	return err
}

// replayRewardCodeReviewModerationWorkflow passes records to acme.reviews.v1.ReviewModerationWorkflowService.
type replayRewardCodeReviewModerationWorkflow struct {
	client reviewsv1.ReviewModerationWorkflowServiceClient
}

func (s replayRewardCodeReviewModerationWorkflow) Deliver(ctx context.Context, rec replayRewardCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListReviewModerationWorkflows, &reviewsv1.ListReviewModerationWorkflowsRequest{Filter: &reviewsv1.ListReviewModerationWorkflowsRequest_Filter{Query: rec.RewardID, OwnerId: rec.CurrencyCode}})
	return err
}

// replayRewardCodeRefundReporting passes records to acme.payments.v1.RefundReportingService.
type replayRewardCodeRefundReporting struct {
	client paymentsv1.RefundReportingServiceClient
}

func (s replayRewardCodeRefundReporting) Deliver(ctx context.Context, rec replayRewardCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.GenerateRefundReport, &paymentsv1.GenerateRefundReportRequest{Details: &paymentsv1.GenerateRefundReportRequest_Details{Format: rec.RewardID, Cron: rec.CurrencyCode}})
	return err
}
