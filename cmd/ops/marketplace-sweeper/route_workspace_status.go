package main

import (
	"context"
	"fmt"

	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeWorkspaceStatus reads acme.datahub.v1.WorkspaceService/GetWorkspace and hands what it keeps to the sink of its kind.
func routeWorkspaceStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := datahubv1.NewWorkspaceServiceClient(conn)
	reply, err := origin.GetWorkspace(ctx, &datahubv1.GetWorkspaceRequest{WorkspaceId: "default-route-workspace-status"})
	if err != nil {
		return fmt.Errorf("acme.datahub.v1.WorkspaceService/GetWorkspace: %w", err)
	}
	row := routeWorkspaceStatusRecord{
		Status:  reply.GetResult().GetStatus(),
		Subject: reply.GetWorkspace().GetSubject(),
	}
	sinks := map[string]routeWorkspaceStatusSink{
		"product-review-workflow":  routeWorkspaceStatusProductReviewWorkflow{client: reviewsv1.NewProductReviewWorkflowServiceClient(conn)},
		"landing-page-integration": routeWorkspaceStatusLandingPageIntegration{client: storefrontv1.NewLandingPageIntegrationServiceClient(conn)},
	}
	return routeRouteWorkspaceStatus(ctx, "landing-page-integration", row, sinks)
}

// routeWorkspaceStatusSink is where routeWorkspaceStatus hands each record.
type routeWorkspaceStatusSink interface {
	Write(ctx context.Context, rec routeWorkspaceStatusRecord) error
}

// routeWorkspaceStatusRecord is what routeWorkspaceStatus keeps of each GetWorkspace response.
type routeWorkspaceStatusRecord struct {
	Status  string
	Subject string
}

// routeWorkspaceStatusProductReviewWorkflow writes records to acme.reviews.v1.ProductReviewWorkflowService.
type routeWorkspaceStatusProductReviewWorkflow struct {
	client reviewsv1.ProductReviewWorkflowServiceClient
}

func (s routeWorkspaceStatusProductReviewWorkflow) Write(ctx context.Context, rec routeWorkspaceStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalProductReviewWorkflow, &reviewsv1.SignalProductReviewWorkflowRequest{ProductReview: &reviewsv1.ProductReview{Notes: rec.Status}, ProductReviewId: rec.Subject})
	return err
}

// routeWorkspaceStatusLandingPageIntegration hands records to acme.storefront.v1.LandingPageIntegrationService.
type routeWorkspaceStatusLandingPageIntegration struct {
	client storefrontv1.LandingPageIntegrationServiceClient
}

func (s routeWorkspaceStatusLandingPageIntegration) Write(ctx context.Context, rec routeWorkspaceStatusRecord) error {
	_, err := s.client.DisconnectLandingPageSource(ctx, &storefrontv1.DisconnectLandingPageSourceRequest{Details: &storefrontv1.DisconnectLandingPageSourceRequest_Details{Endpoint: rec.Status}})
	return err
}

// routeRouteWorkspaceStatus hands a record to the sink registered for kind.
func routeRouteWorkspaceStatus(ctx context.Context, kind string, rec routeWorkspaceStatusRecord, sinks map[string]routeWorkspaceStatusSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
