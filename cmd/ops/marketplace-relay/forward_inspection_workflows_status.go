package main

import (
	"context"
	"fmt"
	"log/slog"

	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardInspectionWorkflowsStatus reads acme.returns.v1.InspectionWorkflowService/ListInspectionWorkflows and hands what it keeps to the sink of its kind.
func forwardInspectionWorkflowsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := returnsv1.NewInspectionWorkflowServiceClient(conn)
	got, err := upstream.ListInspectionWorkflows(ctx, &returnsv1.ListInspectionWorkflowsRequest{OrderBy: "main-forward-inspection-workflows-status"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.InspectionWorkflowService/ListInspectionWorkflows: %w", err)
	}
	entry := forwardInspectionWorkflowsStatusRecord{
		Status:        text.Normalize(got.GetResult().GetStatus()),
		Message:       got.GetResult().GetMessage(),
		NextPageToken: text.Normalize(got.GetPageInfo().GetNextPageToken()),
	}
	return deliverForwardInspectionWorkflowsStatus(ctx, "landing-page-notification", entry, conn)
}

// forwardInspectionWorkflowsStatusSink is where forwardInspectionWorkflowsStatus hands each record.
type forwardInspectionWorkflowsStatusSink interface {
	Deliver(ctx context.Context, rec forwardInspectionWorkflowsStatusRecord) error
}

// forwardInspectionWorkflowsStatusRecord is what forwardInspectionWorkflowsStatus keeps of each ListInspectionWorkflows response.
type forwardInspectionWorkflowsStatusRecord struct {
	Status        string
	Message       string
	NextPageToken string
}

// forwardInspectionWorkflowsStatusPickListWorkflow writes records to acme.warehousing.v1.PickListWorkflowService.
type forwardInspectionWorkflowsStatusPickListWorkflow struct {
	client warehousingv1.PickListWorkflowServiceClient
}

func (s forwardInspectionWorkflowsStatusPickListWorkflow) Deliver(ctx context.Context, rec forwardInspectionWorkflowsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.StartPickListWorkflow, &warehousingv1.StartPickListWorkflowRequest{PickListId: rec.Message})
	return err
}

// forwardInspectionWorkflowsStatusLandingPageNotification writes records to acme.storefront.v1.LandingPageNotificationService.
type forwardInspectionWorkflowsStatusLandingPageNotification struct {
	client storefrontv1.LandingPageNotificationServiceClient
}

func (s forwardInspectionWorkflowsStatusLandingPageNotification) Deliver(ctx context.Context, rec forwardInspectionWorkflowsStatusRecord) error {
	_, err := s.client.SubscribeLandingPageUpdates(ctx, &storefrontv1.SubscribeLandingPageUpdatesRequest{Reason: rec.Message, LandingPageId: rec.Status})
	return err
}

// forwardInspectionWorkflowsStatusLogOnly only logs, for kinds no service takes yet.
type forwardInspectionWorkflowsStatusLogOnly struct{}

func (forwardInspectionWorkflowsStatusLogOnly) Deliver(ctx context.Context, rec forwardInspectionWorkflowsStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverForwardInspectionWorkflowsStatus hands a record to the sink of its kind.
func deliverForwardInspectionWorkflowsStatus(ctx context.Context, kind string, rec forwardInspectionWorkflowsStatusRecord, conn grpc.ClientConnInterface) error {
	var sink forwardInspectionWorkflowsStatusSink = forwardInspectionWorkflowsStatusLogOnly{}
	switch kind {
	case "pick-list-workflow":
		sink = forwardInspectionWorkflowsStatusPickListWorkflow{client: warehousingv1.NewPickListWorkflowServiceClient(conn)}
	case "landing-page-notification":
		sink = forwardInspectionWorkflowsStatusLandingPageNotification{client: storefrontv1.NewLandingPageNotificationServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
