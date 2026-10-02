package main

import (
	"context"
	"fmt"

	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncManifestReportStatus reads acme.shipping.v1.ManifestReportingService/GenerateManifestReport and hands what it keeps to the sink of its kind.
func syncManifestReportStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := shippingv1.NewManifestReportingServiceClient(conn)
	got, err := source.GenerateManifestReport(ctx, &shippingv1.GenerateManifestReportRequest{Reason: "nightly-sync-manifest-report-status"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ManifestReportingService/GenerateManifestReport: %w", err)
	}
	record := syncManifestReportStatusRecord{
		Status:   got.GetResult().GetStatus(),
		ReportID: text.Normalize(got.GetReportId()),
		Message:  got.GetResult().GetMessage(),
		Timezone: got.GetPeriod().GetTimezone(),
	}
	sinks := []syncManifestReportStatusTarget{
		syncManifestReportStatusProductReview{client: reviewsv1.NewProductReviewServiceClient(conn)},
		syncManifestReportStatusBroadcast{client: broadcastsv1.NewBroadcastServiceClient(conn)},
		syncManifestReportStatusCampaignReporting{client: promotionsv1.NewCampaignReportingServiceClient(conn)},
	}
	return sinks[1].Write(ctx, record)
}

// syncManifestReportStatusTarget is where syncManifestReportStatus hands each record.
type syncManifestReportStatusTarget interface {
	Write(ctx context.Context, rec syncManifestReportStatusRecord) error
}

// syncManifestReportStatusRecord is what syncManifestReportStatus keeps of each GenerateManifestReport response.
type syncManifestReportStatusRecord struct {
	Status   string
	ReportID string
	Message  string
	Timezone string
}

// syncManifestReportStatusProductReview hands records to acme.reviews.v1.ProductReviewService.
type syncManifestReportStatusProductReview struct {
	client reviewsv1.ProductReviewServiceClient
}

func (s syncManifestReportStatusProductReview) Write(ctx context.Context, rec syncManifestReportStatusRecord) error {
	_, err := s.client.SearchProductReviews(ctx, &reviewsv1.SearchProductReviewsRequest{Filter: &reviewsv1.SearchProductReviewsRequest_Filter{Region: rec.Message}})
	return err
}

// syncManifestReportStatusBroadcast writes records to acme.broadcasts.v1.BroadcastService.
type syncManifestReportStatusBroadcast struct {
	client broadcastsv1.BroadcastServiceClient
}

func (s syncManifestReportStatusBroadcast) Write(ctx context.Context, rec syncManifestReportStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.DeleteBroadcast, &broadcastsv1.DeleteBroadcastRequest{Reason: rec.Timezone, Etag: rec.Message, BroadcastId: rec.Status})
	return err
}

// syncManifestReportStatusCampaignReporting passes records to acme.promotions.v1.CampaignReportingService.
type syncManifestReportStatusCampaignReporting struct {
	client promotionsv1.CampaignReportingServiceClient
}

func (s syncManifestReportStatusCampaignReporting) Write(ctx context.Context, rec syncManifestReportStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ShareCampaignReport, &promotionsv1.ShareCampaignReportRequest{Details: &promotionsv1.ShareCampaignReportRequest_Details{TemplateId: rec.Message}, Reason: rec.Status})
	return err
}
