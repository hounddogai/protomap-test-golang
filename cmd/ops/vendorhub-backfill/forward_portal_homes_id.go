package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	employeeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employeeportal/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// forwardPortalHomesID reads acme.employeeportal.v1.PortalHomeQueryService/BrowsePortalHomes and hands what it keeps to the sink of its kind.
func forwardPortalHomesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := employeeportalv1.NewPortalHomeQueryServiceClient(conn)
	resp, err := reader.BrowsePortalHomes(ctx, &employeeportalv1.BrowsePortalHomesRequest{OrderBy: "live-forward-portal-homes-id"})
	if err != nil {
		return fmt.Errorf("acme.employeeportal.v1.PortalHomeQueryService/BrowsePortalHomes: %w", err)
	}
	entry := forwardPortalHomesIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		NextPageToken: text.Normalize(resp.GetPageInfo().GetNextPageToken()),
		Message:       resp.GetResult().GetMessage(),
	}
	return dispatchForwardPortalHomesID(ctx, "gift-card-batch-query", entry, conn)
}

// forwardPortalHomesIDWriter is where forwardPortalHomesID hands each record.
type forwardPortalHomesIDWriter interface {
	Write(ctx context.Context, rec forwardPortalHomesIDRecord) error
}

// forwardPortalHomesIDRecord is what forwardPortalHomesID keeps of each BrowsePortalHomes response.
type forwardPortalHomesIDRecord struct {
	CorrelationID string
	NextPageToken string
	Message       string
}

// forwardPortalHomesIDSellerListingWorkflow writes records to acme.sellers.v1.SellerListingWorkflowService.
type forwardPortalHomesIDSellerListingWorkflow struct {
	client sellersv1.SellerListingWorkflowServiceClient
}

func (s forwardPortalHomesIDSellerListingWorkflow) Write(ctx context.Context, rec forwardPortalHomesIDRecord) error {
	_, err := s.client.ListSellerListingWorkflows(ctx, &sellersv1.ListSellerListingWorkflowsRequest{Filter: &sellersv1.ListSellerListingWorkflowsRequest_Filter{Region: rec.NextPageToken, OwnerId: rec.Message}, OrderBy: rec.CorrelationID})
	return err
}

// forwardPortalHomesIDGiftCardBatchQuery hands records to acme.giftcards.v1.GiftCardBatchQueryService.
type forwardPortalHomesIDGiftCardBatchQuery struct {
	client giftcardsv1.GiftCardBatchQueryServiceClient
}

func (s forwardPortalHomesIDGiftCardBatchQuery) Write(ctx context.Context, rec forwardPortalHomesIDRecord) error {
	_, err := s.client.FindGiftCardBatches(ctx, &giftcardsv1.FindGiftCardBatchesRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}

// forwardPortalHomesIDReviewModerationQuery passes records to acme.reviews.v1.ReviewModerationQueryService.
type forwardPortalHomesIDReviewModerationQuery struct {
	client reviewsv1.ReviewModerationQueryServiceClient
}

func (s forwardPortalHomesIDReviewModerationQuery) Write(ctx context.Context, rec forwardPortalHomesIDRecord) error {
	_, err := s.client.FindReviewModerations(ctx, &reviewsv1.FindReviewModerationsRequest{Filter: &reviewsv1.FindReviewModerationsRequest_Filter{Region: rec.CorrelationID}})
	return err
}

// forwardPortalHomesIDLogOnly only logs, for kinds no service takes yet.
type forwardPortalHomesIDLogOnly struct{}

func (forwardPortalHomesIDLogOnly) Write(ctx context.Context, rec forwardPortalHomesIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchForwardPortalHomesID picks the writer of a kind and runs it.
func dispatchForwardPortalHomesID(ctx context.Context, kind string, rec forwardPortalHomesIDRecord, conn grpc.ClientConnInterface) error {
	write := forwardPortalHomesIDLogOnly{}.Write
	switch kind {
	case "seller-listing-workflow":
		write = forwardPortalHomesIDSellerListingWorkflow{client: sellersv1.NewSellerListingWorkflowServiceClient(conn)}.Write
	case "gift-card-batch-query":
		write = forwardPortalHomesIDGiftCardBatchQuery{client: giftcardsv1.NewGiftCardBatchQueryServiceClient(conn)}.Write
	case "review-moderation-query":
		write = forwardPortalHomesIDReviewModerationQuery{client: reviewsv1.NewReviewModerationQueryServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
