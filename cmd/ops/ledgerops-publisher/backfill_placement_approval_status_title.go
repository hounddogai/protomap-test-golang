package main

import (
	"context"
	"fmt"

	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	yardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/yards/v1"
	"google.golang.org/grpc"
)

// backfillPlacementApprovalStatusTitle reads acme.merchandising.v1.PlacementApprovalService/GetPlacementApprovalStatus and hands what it keeps to the sink of its kind.
func backfillPlacementApprovalStatusTitle(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := merchandisingv1.NewPlacementApprovalServiceClient(conn)
	got, err := upstream.GetPlacementApprovalStatus(ctx, &merchandisingv1.GetPlacementApprovalStatusRequest{PlacementId: "primary-backfill-placement-approval-status-title"})
	if err != nil {
		return fmt.Errorf("acme.merchandising.v1.PlacementApprovalService/GetPlacementApprovalStatus: %w", err)
	}
	entry := backfillPlacementApprovalStatusTitleRecord{
		Title:         got.GetPlacement().GetTitle(),
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
	}
	sinks := map[string]backfillPlacementApprovalStatusTitleDestination{
		"order-amendment-lifecycle": backfillPlacementApprovalStatusTitleOrderAmendmentLifecycle{client: ordersv1.NewOrderAmendmentLifecycleServiceClient(conn)},
		"product-review-approval":   backfillPlacementApprovalStatusTitleProductReviewApproval{client: reviewsv1.NewProductReviewApprovalServiceClient(conn)},
		"yard":                      backfillPlacementApprovalStatusTitleYard{client: yardsv1.NewYardServiceClient(conn)},
	}
	return routeBackfillPlacementApprovalStatusTitle(ctx, "product-review-approval", entry, sinks)
}

// backfillPlacementApprovalStatusTitleDestination is where backfillPlacementApprovalStatusTitle hands each record.
type backfillPlacementApprovalStatusTitleDestination interface {
	Write(ctx context.Context, rec backfillPlacementApprovalStatusTitleRecord) error
}

// backfillPlacementApprovalStatusTitleRecord is what backfillPlacementApprovalStatusTitle keeps of each GetPlacementApprovalStatus response.
type backfillPlacementApprovalStatusTitleRecord struct {
	Title         string
	CorrelationID string
	Status        string
}

// backfillPlacementApprovalStatusTitleOrderAmendmentLifecycle hands records to acme.orders.v1.OrderAmendmentLifecycleService.
type backfillPlacementApprovalStatusTitleOrderAmendmentLifecycle struct {
	client ordersv1.OrderAmendmentLifecycleServiceClient
}

func (s backfillPlacementApprovalStatusTitleOrderAmendmentLifecycle) Write(ctx context.Context, rec backfillPlacementApprovalStatusTitleRecord) error {
	_, err := s.client.TerminateOrderAmendment(ctx, &ordersv1.TerminateOrderAmendmentRequest{OrderAmendmentId: rec.Status, Details: &ordersv1.TerminateOrderAmendmentRequest_Details{ReasonCode: rec.CorrelationID}, Reason: rec.Title})
	return err
}

// backfillPlacementApprovalStatusTitleProductReviewApproval sends records to acme.reviews.v1.ProductReviewApprovalService.
type backfillPlacementApprovalStatusTitleProductReviewApproval struct {
	client reviewsv1.ProductReviewApprovalServiceClient
}

func (s backfillPlacementApprovalStatusTitleProductReviewApproval) Write(ctx context.Context, rec backfillPlacementApprovalStatusTitleRecord) error {
	_, err := s.client.RecallProductReview(ctx, &reviewsv1.RecallProductReviewRequest{Reason: rec.Title})
	return err
}

// backfillPlacementApprovalStatusTitleYard passes records to acme.yards.v1.YardService.
type backfillPlacementApprovalStatusTitleYard struct{ client yardsv1.YardServiceClient }

func (s backfillPlacementApprovalStatusTitleYard) Write(ctx context.Context, rec backfillPlacementApprovalStatusTitleRecord) error {
	_, err := s.client.CreateYard(ctx, &yardsv1.CreateYardRequest{RequestId: rec.Status, Yard: &yardsv1.Yard{Code: rec.Title, Name: rec.CorrelationID}})
	return err
}

// routeBackfillPlacementApprovalStatusTitle hands a record to the sink registered for kind.
func routeBackfillPlacementApprovalStatusTitle(ctx context.Context, kind string, rec backfillPlacementApprovalStatusTitleRecord, sinks map[string]backfillPlacementApprovalStatusTitleDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
