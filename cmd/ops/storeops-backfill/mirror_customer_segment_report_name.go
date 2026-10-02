package main

import (
	"context"
	"fmt"
	"os"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	ratelimitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ratelimiting/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorCustomerSegmentReportName reads acme.customers.v1.CustomerSegmentReportingService/FetchCustomerSegmentReport and hands what it keeps to the sink of its kind.
func mirrorCustomerSegmentReportName(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := customersv1.NewCustomerSegmentReportingServiceClient(conn)
	resp, err := origin.FetchCustomerSegmentReport(ctx, &customersv1.FetchCustomerSegmentReportRequest{CustomerSegmentId: "nightly-mirror-customer-segment-report-name"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.CustomerSegmentReportingService/FetchCustomerSegmentReport: %w", err)
	}
	record := mirrorCustomerSegmentReportNameRecord{
		Name:              resp.GetCustomerSegment().GetName(),
		Status:            resp.GetResult().GetStatus(),
		Message:           resp.GetResult().GetMessage(),
		CustomerSegmentID: text.Normalize(resp.GetCustomerSegment().GetCustomerSegmentId()),
	}
	sinks := map[string]mirrorCustomerSegmentReportNameTarget{
		"review-moderation-workflow": mirrorCustomerSegmentReportNameReviewModerationWorkflow{client: reviewsv1.NewReviewModerationWorkflowServiceClient(conn)},
		"rate-limit":                 mirrorCustomerSegmentReportNameRateLimit{client: ratelimitingv1.NewRateLimitServiceClient(conn)},
		"product-variant-reporting":  mirrorCustomerSegmentReportNameProductVariantReporting{client: catalogv1.NewProductVariantReportingServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("MIRROR_CUSTOMER_SEGMENT_REPORT_NAME_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, record)
}

// mirrorCustomerSegmentReportNameTarget is where mirrorCustomerSegmentReportName hands each record.
type mirrorCustomerSegmentReportNameTarget interface {
	Write(ctx context.Context, rec mirrorCustomerSegmentReportNameRecord) error
}

// mirrorCustomerSegmentReportNameRecord is what mirrorCustomerSegmentReportName keeps of each FetchCustomerSegmentReport response.
type mirrorCustomerSegmentReportNameRecord struct {
	Name              string
	Status            string
	Message           string
	CustomerSegmentID string
}

// mirrorCustomerSegmentReportNameReviewModerationWorkflow sends records to acme.reviews.v1.ReviewModerationWorkflowService.
type mirrorCustomerSegmentReportNameReviewModerationWorkflow struct {
	client reviewsv1.ReviewModerationWorkflowServiceClient
}

func (s mirrorCustomerSegmentReportNameReviewModerationWorkflow) Write(ctx context.Context, rec mirrorCustomerSegmentReportNameRecord) error {
	_, err := s.client.SignalReviewModerationWorkflow(ctx, &reviewsv1.SignalReviewModerationWorkflowRequest{Details: &reviewsv1.SignalReviewModerationWorkflowRequest_Details{InitiatedBy: rec.Message}, ReviewModeration: &reviewsv1.ReviewModeration{ReviewModerationId: rec.Name}, ReviewModerationId: rec.CustomerSegmentID})
	return err
}

// mirrorCustomerSegmentReportNameRateLimit sends records to acme.ratelimiting.v1.RateLimitService.
type mirrorCustomerSegmentReportNameRateLimit struct {
	client ratelimitingv1.RateLimitServiceClient
}

func (s mirrorCustomerSegmentReportNameRateLimit) Write(ctx context.Context, rec mirrorCustomerSegmentReportNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.DeleteRateLimit, &ratelimitingv1.DeleteRateLimitRequest{Etag: rec.Message, RateLimitId: rec.CustomerSegmentID})
	return err
}

// mirrorCustomerSegmentReportNameProductVariantReporting sends records to acme.catalog.v1.ProductVariantReportingService.
type mirrorCustomerSegmentReportNameProductVariantReporting struct {
	client catalogv1.ProductVariantReportingServiceClient
}

func (s mirrorCustomerSegmentReportNameProductVariantReporting) Write(ctx context.Context, rec mirrorCustomerSegmentReportNameRecord) error {
	_, err := s.client.ListProductVariantReports(ctx, &catalogv1.ListProductVariantReportsRequest{Page: &commonv1.PageRequest{PageToken: rec.Name}, Filter: &catalogv1.ListProductVariantReportsRequest_Filter{OwnerId: rec.CustomerSegmentID}})
	return err
}
