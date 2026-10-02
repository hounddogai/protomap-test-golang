package main

import (
	"context"
	"fmt"

	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillReviewVoteMessage reads acme.reviews.v1.ReviewVoteCalculationService/CalculateReviewVote and hands what it keeps to acme.payments.v1.PayoutApprovalService.
func backfillReviewVoteMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := reviewsv1.NewReviewVoteCalculationServiceClient(conn)
	resp, err := source.CalculateReviewVote(ctx, &reviewsv1.CalculateReviewVoteRequest{ReviewVoteId: "nightly-backfill-review-vote-message"})
	if err != nil {
		return fmt.Errorf("acme.reviews.v1.ReviewVoteCalculationService/CalculateReviewVote: %w", err)
	}
	record := backfillReviewVoteMessageRecord{
		Message:      resp.GetResult().GetMessage(),
		Source:       text.Normalize(resp.GetReviewVote().GetSource()),
		CurrencyCode: text.Normalize(resp.GetBreakdown().GetCurrencyCode()),
		Kind:         text.Normalize(resp.GetReviewVote().GetKind()),
	}
	return backfillReviewVoteMessagePayoutApproval{client: paymentsv1.NewPayoutApprovalServiceClient(conn)}.Apply(ctx, record)
}

// backfillReviewVoteMessageRecord is what backfillReviewVoteMessage keeps of each CalculateReviewVote response.
type backfillReviewVoteMessageRecord struct {
	Message      string
	Source       string
	CurrencyCode string
	Kind         string
}

// backfillReviewVoteMessagePayoutApproval sends records to acme.payments.v1.PayoutApprovalService.
type backfillReviewVoteMessagePayoutApproval struct {
	client paymentsv1.PayoutApprovalServiceClient
}

func (s backfillReviewVoteMessagePayoutApproval) Apply(ctx context.Context, rec backfillReviewVoteMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecallPayout, &paymentsv1.RecallPayoutRequest{PayoutId: rec.Message, Details: &paymentsv1.RecallPayoutRequest_Details{Comment: rec.Kind}})
	return err
}
