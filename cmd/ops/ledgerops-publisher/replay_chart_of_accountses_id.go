package main

import (
	"context"
	"fmt"
	"log/slog"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayChartOfAccountsesID reads acme.accounting.v1.ChartOfAccountsQueryService/ResolveChartOfAccountses and hands what it keeps to the sink of its kind.
func replayChartOfAccountsesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := accountingv1.NewChartOfAccountsQueryServiceClient(conn)
	found, err := reader.ResolveChartOfAccountses(ctx, &accountingv1.ResolveChartOfAccountsesRequest{})
	if err != nil {
		return fmt.Errorf("acme.accounting.v1.ChartOfAccountsQueryService/ResolveChartOfAccountses: %w", err)
	}
	rec := replayChartOfAccountsesIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		NextPageToken: text.Normalize(found.GetPageInfo().GetNextPageToken()),
		Message:       found.GetResult().GetMessage(),
	}
	return dispatchReplayChartOfAccountsesID(ctx, "seller-listing-lifecycle", rec, conn)
}

// replayChartOfAccountsesIDWriter is where replayChartOfAccountsesID hands each record.
type replayChartOfAccountsesIDWriter interface {
	Write(ctx context.Context, rec replayChartOfAccountsesIDRecord) error
}

// replayChartOfAccountsesIDRecord is what replayChartOfAccountsesID keeps of each ResolveChartOfAccountses response.
type replayChartOfAccountsesIDRecord struct {
	CorrelationID string
	NextPageToken string
	Message       string
}

// replayChartOfAccountsesIDReviewVoteApproval writes records to acme.reviews.v1.ReviewVoteApprovalService.
type replayChartOfAccountsesIDReviewVoteApproval struct {
	client reviewsv1.ReviewVoteApprovalServiceClient
}

func (s replayChartOfAccountsesIDReviewVoteApproval) Write(ctx context.Context, rec replayChartOfAccountsesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.EscalateReviewVote, &reviewsv1.EscalateReviewVoteRequest{Reason: rec.CorrelationID})
	return err
}

// replayChartOfAccountsesIDSellerListingLifecycle sends records to acme.sellers.v1.SellerListingLifecycleService.
type replayChartOfAccountsesIDSellerListingLifecycle struct {
	client sellersv1.SellerListingLifecycleServiceClient
}

func (s replayChartOfAccountsesIDSellerListingLifecycle) Write(ctx context.Context, rec replayChartOfAccountsesIDRecord) error {
	_, err := s.client.ExpireSellerListing(ctx, &sellersv1.ExpireSellerListingRequest{Details: &sellersv1.ExpireSellerListingRequest_Details{ReasonCode: rec.Message}})
	return err
}

// replayChartOfAccountsesIDLogOnly only logs, for kinds no service takes yet.
type replayChartOfAccountsesIDLogOnly struct{}

func (replayChartOfAccountsesIDLogOnly) Write(ctx context.Context, rec replayChartOfAccountsesIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchReplayChartOfAccountsesID picks the writer of a kind and runs it.
func dispatchReplayChartOfAccountsesID(ctx context.Context, kind string, rec replayChartOfAccountsesIDRecord, conn grpc.ClientConnInterface) error {
	write := replayChartOfAccountsesIDLogOnly{}.Write
	switch kind {
	case "review-vote-approval":
		write = replayChartOfAccountsesIDReviewVoteApproval{client: reviewsv1.NewReviewVoteApprovalServiceClient(conn)}.Write
	case "seller-listing-lifecycle":
		write = replayChartOfAccountsesIDSellerListingLifecycle{client: sellersv1.NewSellerListingLifecycleServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
