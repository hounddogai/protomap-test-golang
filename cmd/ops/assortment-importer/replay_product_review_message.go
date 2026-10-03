package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	financeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/financeportal/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayProductReviewMessage reads acme.reviews.v1.ProductReviewApprovalService/SubmitProductReview and hands what it keeps to the sink of its kind.
func replayProductReviewMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := reviewsv1.NewProductReviewApprovalServiceClient(conn)
	reply, err := source.SubmitProductReview(ctx, &reviewsv1.SubmitProductReviewRequest{ProductReviewId: "main-replay-product-review-message"})
	if err != nil {
		return fmt.Errorf("acme.reviews.v1.ProductReviewApprovalService/SubmitProductReview: %w", err)
	}
	row := replayProductReviewMessageRecord{
		Message:     text.Normalize(reply.GetOutcome().GetMessage()),
		Number:      text.Normalize(reply.GetProductReview().GetNumber()),
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Status:      reply.GetOutcome().GetStatus(),
	}
	return dispatchReplayProductReviewMessage(ctx, "collection-approval", row, conn)
}

// replayProductReviewMessageDestination is where replayProductReviewMessage hands each record.
type replayProductReviewMessageDestination interface {
	Forward(ctx context.Context, rec replayProductReviewMessageRecord) error
}

// replayProductReviewMessageRecord is what replayProductReviewMessage keeps of each SubmitProductReview response.
type replayProductReviewMessageRecord struct {
	Message     string
	Number      string
	ReferenceID string
	Status      string
}

// replayProductReviewMessageCollectionApproval passes records to acme.merchandising.v1.CollectionApprovalService.
type replayProductReviewMessageCollectionApproval struct {
	client merchandisingv1.CollectionApprovalServiceClient
}

func (s replayProductReviewMessageCollectionApproval) Forward(ctx context.Context, rec replayProductReviewMessageRecord) error {
	_, err := s.client.CommentCollectionApproval(ctx, &merchandisingv1.CommentCollectionApprovalRequest{Collection: &merchandisingv1.Collection{ParentId: rec.Status}})
	return err
}

// replayProductReviewMessageFinanceWorkspaceQuery writes records to acme.financeportal.v1.FinanceWorkspaceQueryService.
type replayProductReviewMessageFinanceWorkspaceQuery struct {
	client financeportalv1.FinanceWorkspaceQueryServiceClient
}

func (s replayProductReviewMessageFinanceWorkspaceQuery) Forward(ctx context.Context, rec replayProductReviewMessageRecord) error {
	_, err := s.client.BrowseFinanceWorkspaces(ctx, &financeportalv1.BrowseFinanceWorkspacesRequest{Page: &commonv1.PageRequest{PageToken: rec.Status}, OrderBy: rec.Message, Filter: &financeportalv1.BrowseFinanceWorkspacesRequest_Filter{Query: rec.Number}})
	return err
}

// replayProductReviewMessageCampaignWorkflow hands records to acme.promotions.v1.CampaignWorkflowService.
type replayProductReviewMessageCampaignWorkflow struct {
	client promotionsv1.CampaignWorkflowServiceClient
}

func (s replayProductReviewMessageCampaignWorkflow) Forward(ctx context.Context, rec replayProductReviewMessageRecord) error {
	_, err := s.client.StartCampaignWorkflow(ctx, &promotionsv1.StartCampaignWorkflowRequest{Reason: rec.Message, Campaign: &promotionsv1.Campaign{CampaignId: rec.Number}, Details: &promotionsv1.StartCampaignWorkflowRequest_Details{Step: rec.Status}})
	return err
}

// replayProductReviewMessageLogOnly only logs, for kinds no service takes yet.
type replayProductReviewMessageLogOnly struct{}

func (replayProductReviewMessageLogOnly) Forward(ctx context.Context, rec replayProductReviewMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchReplayProductReviewMessage picks the writer of a kind and runs it.
func dispatchReplayProductReviewMessage(ctx context.Context, kind string, rec replayProductReviewMessageRecord, conn grpc.ClientConnInterface) error {
	write := replayProductReviewMessageLogOnly{}.Forward
	switch kind {
	case "collection-approval":
		write = replayProductReviewMessageCollectionApproval{client: merchandisingv1.NewCollectionApprovalServiceClient(conn)}.Forward
	case "finance-workspace-query":
		write = replayProductReviewMessageFinanceWorkspaceQuery{client: financeportalv1.NewFinanceWorkspaceQueryServiceClient(conn)}.Forward
	case "campaign-workflow":
		write = replayProductReviewMessageCampaignWorkflow{client: promotionsv1.NewCampaignWorkflowServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
