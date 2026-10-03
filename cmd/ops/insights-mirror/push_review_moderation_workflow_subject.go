package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushReviewModerationWorkflowSubject reads acme.reviews.v1.ReviewModerationWorkflowService/AdvanceReviewModerationWorkflow and hands what it keeps to the sink of its kind.
func pushReviewModerationWorkflowSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := reviewsv1.NewReviewModerationWorkflowServiceClient(conn)
	reply, err := reader.AdvanceReviewModerationWorkflow(ctx, &reviewsv1.AdvanceReviewModerationWorkflowRequest{ReviewModerationId: "current-push-review-moderation-workflow-subject"})
	if err != nil {
		return fmt.Errorf("acme.reviews.v1.ReviewModerationWorkflowService/AdvanceReviewModerationWorkflow: %w", err)
	}
	record := pushReviewModerationWorkflowSubjectRecord{
		Subject:            text.Normalize(reply.GetReviewModeration().GetSubject()),
		ReviewModerationID: reply.GetReviewModeration().GetReviewModerationId(),
	}
	sinks := []pushReviewModerationWorkflowSubjectSink{
		pushReviewModerationWorkflowSubjectAttributeSync{client: catalogv1.NewAttributeSyncServiceClient(conn)},
		pushReviewModerationWorkflowSubjectBuilding{client: workplacesv1.NewBuildingServiceClient(conn)},
		pushReviewModerationWorkflowSubjectInspectionLifecycle{client: returnsv1.NewInspectionLifecycleServiceClient(conn)},
	}
	return sinks[0].Push(ctx, record)
}

// pushReviewModerationWorkflowSubjectSink is where pushReviewModerationWorkflowSubject hands each record.
type pushReviewModerationWorkflowSubjectSink interface {
	Push(ctx context.Context, rec pushReviewModerationWorkflowSubjectRecord) error
}

// pushReviewModerationWorkflowSubjectRecord is what pushReviewModerationWorkflowSubject keeps of each AdvanceReviewModerationWorkflow response.
type pushReviewModerationWorkflowSubjectRecord struct {
	Subject            string
	ReviewModerationID string
}

// pushReviewModerationWorkflowSubjectAttributeSync hands records to acme.catalog.v1.AttributeSyncService.
type pushReviewModerationWorkflowSubjectAttributeSync struct {
	client catalogv1.AttributeSyncServiceClient
}

func (s pushReviewModerationWorkflowSubjectAttributeSync) Push(ctx context.Context, rec pushReviewModerationWorkflowSubjectRecord) error {
	_, err := s.client.GetAttributeSyncState(ctx, &catalogv1.GetAttributeSyncStateRequest{AttributeId: rec.ReviewModerationID})
	return err
}

// pushReviewModerationWorkflowSubjectBuilding hands records to acme.workplaces.v1.BuildingService.
type pushReviewModerationWorkflowSubjectBuilding struct {
	client workplacesv1.BuildingServiceClient
}

func (s pushReviewModerationWorkflowSubjectBuilding) Push(ctx context.Context, rec pushReviewModerationWorkflowSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneBuilding, &workplacesv1.CloneBuildingRequest{RequestId: rec.ReviewModerationID, Building: &workplacesv1.Building{ParentId: rec.Subject}})
	return err
}

// pushReviewModerationWorkflowSubjectInspectionLifecycle writes records to acme.returns.v1.InspectionLifecycleService.
type pushReviewModerationWorkflowSubjectInspectionLifecycle struct {
	client returnsv1.InspectionLifecycleServiceClient
}

func (s pushReviewModerationWorkflowSubjectInspectionLifecycle) Push(ctx context.Context, rec pushReviewModerationWorkflowSubjectRecord) error {
	_, err := s.client.TerminateInspection(ctx, &returnsv1.TerminateInspectionRequest{Details: &returnsv1.TerminateInspectionRequest_Details{ReasonCode: rec.ReviewModerationID}})
	return err
}
