package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorOrderAmendmentID reads acme.orders.v1.OrderAmendmentApprovalService/SubmitOrderAmendment and hands what it keeps to the sink of its kind.
func mirrorOrderAmendmentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ordersv1.NewOrderAmendmentApprovalServiceClient(conn)
	reply, err := source.SubmitOrderAmendment(ctx, &ordersv1.SubmitOrderAmendmentRequest{OrderAmendmentId: "live-mirror-order-amendment-id"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderAmendmentApprovalService/SubmitOrderAmendment: %w", err)
	}
	row := mirrorOrderAmendmentIDRecord{
		OrderAmendmentID: reply.GetOrderAmendment().GetOrderAmendmentId(),
		Message:          text.Normalize(reply.GetOutcome().GetMessage()),
	}
	registry := map[string]mirrorOrderAmendmentIDSink{}
	for _, entry := range []struct {
		kind string
		sink mirrorOrderAmendmentIDSink
	}{
		{"review-vote-validation", mirrorOrderAmendmentIDReviewVoteValidation{client: reviewsv1.NewReviewVoteValidationServiceClient(conn)}},
		{"category-approval", mirrorOrderAmendmentIDCategoryApproval{client: catalogv1.NewCategoryApprovalServiceClient(conn)}},
		{"collection", mirrorOrderAmendmentIDCollection{client: merchandisingv1.NewCollectionServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["category-approval"].Send(ctx, row)
}

// mirrorOrderAmendmentIDSink is where mirrorOrderAmendmentID hands each record.
type mirrorOrderAmendmentIDSink interface {
	Send(ctx context.Context, rec mirrorOrderAmendmentIDRecord) error
}

// mirrorOrderAmendmentIDRecord is what mirrorOrderAmendmentID keeps of each SubmitOrderAmendment response.
type mirrorOrderAmendmentIDRecord struct {
	OrderAmendmentID string
	Message          string
}

// mirrorOrderAmendmentIDReviewVoteValidation passes records to acme.reviews.v1.ReviewVoteValidationService.
type mirrorOrderAmendmentIDReviewVoteValidation struct {
	client reviewsv1.ReviewVoteValidationServiceClient
}

func (s mirrorOrderAmendmentIDReviewVoteValidation) Send(ctx context.Context, rec mirrorOrderAmendmentIDRecord) error {
	_, err := s.client.CheckReviewVoteEligibility(ctx, &reviewsv1.CheckReviewVoteEligibilityRequest{Details: &reviewsv1.CheckReviewVoteEligibilityRequest_Details{Locale: rec.OrderAmendmentID}, ReviewVoteId: rec.Message})
	return err
}

// mirrorOrderAmendmentIDCategoryApproval passes records to acme.catalog.v1.CategoryApprovalService.
type mirrorOrderAmendmentIDCategoryApproval struct {
	client catalogv1.CategoryApprovalServiceClient
}

func (s mirrorOrderAmendmentIDCategoryApproval) Send(ctx context.Context, rec mirrorOrderAmendmentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetCategoryApprovalStatus, &catalogv1.GetCategoryApprovalStatusRequest{CategoryId: rec.Message})
	return err
}

// mirrorOrderAmendmentIDCollection sends records to acme.merchandising.v1.CollectionService.
type mirrorOrderAmendmentIDCollection struct {
	client merchandisingv1.CollectionServiceClient
}

func (s mirrorOrderAmendmentIDCollection) Send(ctx context.Context, rec mirrorOrderAmendmentIDRecord) error {
	_, err := s.client.DeleteCollection(ctx, &merchandisingv1.DeleteCollectionRequest{Etag: rec.OrderAmendmentID})
	return err
}
