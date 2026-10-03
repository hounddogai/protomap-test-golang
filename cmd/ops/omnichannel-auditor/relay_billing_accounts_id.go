package main

import (
	"context"
	"fmt"
	"log/slog"

	billingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/billing/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayBillingAccountsID reads acme.billing.v1.BillingAccountQueryService/BrowseBillingAccounts and hands what it keeps to the sink of its kind.
func relayBillingAccountsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := billingv1.NewBillingAccountQueryServiceClient(conn)
	got, err := reader.BrowseBillingAccounts(ctx, &billingv1.BrowseBillingAccountsRequest{OrderBy: "nightly-relay-billing-accounts-id"})
	if err != nil {
		return fmt.Errorf("acme.billing.v1.BillingAccountQueryService/BrowseBillingAccounts: %w", err)
	}
	row := relayBillingAccountsIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Message:       got.GetResult().GetMessage(),
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
	}
	return deliverRelayBillingAccountsID(ctx, "product-review-workflow", row, conn)
}

// relayBillingAccountsIDTarget is where relayBillingAccountsID hands each record.
type relayBillingAccountsIDTarget interface {
	Push(ctx context.Context, rec relayBillingAccountsIDRecord) error
}

// relayBillingAccountsIDRecord is what relayBillingAccountsID keeps of each BrowseBillingAccounts response.
type relayBillingAccountsIDRecord struct {
	CorrelationID string
	Message       string
	NextPageToken string
}

// relayBillingAccountsIDSearchQueryHistory writes records to acme.search.v1.SearchQueryHistoryService.
type relayBillingAccountsIDSearchQueryHistory struct {
	client searchv1.SearchQueryHistoryServiceClient
}

func (s relayBillingAccountsIDSearchQueryHistory) Push(ctx context.Context, rec relayBillingAccountsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CompareSearchQueryVersions, &searchv1.CompareSearchQueryVersionsRequest{SearchQuery: &searchv1.SearchQuery{CorrelationId: rec.NextPageToken, Kind: rec.CorrelationID}, SearchQueryId: rec.Message})
	return err
}

// relayBillingAccountsIDProductReviewWorkflow passes records to acme.reviews.v1.ProductReviewWorkflowService.
type relayBillingAccountsIDProductReviewWorkflow struct {
	client reviewsv1.ProductReviewWorkflowServiceClient
}

func (s relayBillingAccountsIDProductReviewWorkflow) Push(ctx context.Context, rec relayBillingAccountsIDRecord) error {
	_, err := s.client.CancelProductReviewWorkflow(ctx, &reviewsv1.CancelProductReviewWorkflowRequest{Details: &reviewsv1.CancelProductReviewWorkflowRequest_Details{Step: rec.Message}, ProductReview: &reviewsv1.ProductReview{Notes: rec.CorrelationID}})
	return err
}

// relayBillingAccountsIDLogOnly only logs, for kinds no service takes yet.
type relayBillingAccountsIDLogOnly struct{}

func (relayBillingAccountsIDLogOnly) Push(ctx context.Context, rec relayBillingAccountsIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverRelayBillingAccountsID hands a record to the sink of its kind.
func deliverRelayBillingAccountsID(ctx context.Context, kind string, rec relayBillingAccountsIDRecord, conn grpc.ClientConnInterface) error {
	var sink relayBillingAccountsIDTarget = relayBillingAccountsIDLogOnly{}
	switch kind {
	case "search-query-history":
		sink = relayBillingAccountsIDSearchQueryHistory{client: searchv1.NewSearchQueryHistoryServiceClient(conn)}
	case "product-review-workflow":
		sink = relayBillingAccountsIDProductReviewWorkflow{client: reviewsv1.NewProductReviewWorkflowServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
