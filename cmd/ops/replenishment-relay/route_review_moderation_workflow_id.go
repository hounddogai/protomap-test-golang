package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	lineagev1 "github.com/hounddogai/protomap-test-golang/gen/acme/lineage/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	prescriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/prescriptions/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeReviewModerationWorkflowID reads acme.reviews.v1.ReviewModerationWorkflowService/InspectReviewModerationWorkflow and hands what it keeps to the sink of its kind.
func routeReviewModerationWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := reviewsv1.NewReviewModerationWorkflowServiceClient(conn)
	got, err := upstream.InspectReviewModerationWorkflow(ctx, &reviewsv1.InspectReviewModerationWorkflowRequest{ReviewModerationId: "main-route-review-moderation-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.reviews.v1.ReviewModerationWorkflowService/InspectReviewModerationWorkflow: %w", err)
	}
	rec := routeReviewModerationWorkflowIDRecord{
		CorrelationID:      got.GetResult().GetCorrelationId(),
		Status:             got.GetResult().GetStatus(),
		ReviewModerationID: got.GetReviewModeration().GetReviewModerationId(),
	}
	sinks := []routeReviewModerationWorkflowIDTarget{
		routeReviewModerationWorkflowIDLineageNodeCalculation{client: lineagev1.NewLineageNodeCalculationServiceClient(conn)},
		routeReviewModerationWorkflowIDMerchandisingRuleApproval{client: merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)},
		routeReviewModerationWorkflowIDPrescriptionQuery{client: prescriptionsv1.NewPrescriptionQueryServiceClient(conn)},
		routeReviewModerationWorkflowIDReturnLabelApproval{client: returnsv1.NewReturnLabelApprovalServiceClient(conn)},
	}
	return sinks[2].Forward(ctx, rec)
}

// routeReviewModerationWorkflowIDTarget is where routeReviewModerationWorkflowID hands each record.
type routeReviewModerationWorkflowIDTarget interface {
	Forward(ctx context.Context, rec routeReviewModerationWorkflowIDRecord) error
}

// routeReviewModerationWorkflowIDRecord is what routeReviewModerationWorkflowID keeps of each InspectReviewModerationWorkflow response.
type routeReviewModerationWorkflowIDRecord struct {
	CorrelationID      string
	Status             string
	ReviewModerationID string
}

// routeReviewModerationWorkflowIDLineageNodeCalculation passes records to acme.lineage.v1.LineageNodeCalculationService.
type routeReviewModerationWorkflowIDLineageNodeCalculation struct {
	client lineagev1.LineageNodeCalculationServiceClient
}

func (s routeReviewModerationWorkflowIDLineageNodeCalculation) Forward(ctx context.Context, rec routeReviewModerationWorkflowIDRecord) error {
	_, err := s.client.SimulateLineageNode(ctx, &lineagev1.SimulateLineageNodeRequest{LineageNode: &lineagev1.LineageNode{Name: rec.CorrelationID, LineageNodeId: rec.ReviewModerationID}, Reason: rec.Status})
	return err
}

// routeReviewModerationWorkflowIDMerchandisingRuleApproval writes records to acme.merchandising.v1.MerchandisingRuleApprovalService.
type routeReviewModerationWorkflowIDMerchandisingRuleApproval struct {
	client merchandisingv1.MerchandisingRuleApprovalServiceClient
}

func (s routeReviewModerationWorkflowIDMerchandisingRuleApproval) Forward(ctx context.Context, rec routeReviewModerationWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListPendingMerchandisingRules, &merchandisingv1.ListPendingMerchandisingRulesRequest{Filter: &merchandisingv1.ListPendingMerchandisingRulesRequest_Filter{Query: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}

// routeReviewModerationWorkflowIDPrescriptionQuery writes records to acme.prescriptions.v1.PrescriptionQueryService.
type routeReviewModerationWorkflowIDPrescriptionQuery struct {
	client prescriptionsv1.PrescriptionQueryServiceClient
}

func (s routeReviewModerationWorkflowIDPrescriptionQuery) Forward(ctx context.Context, rec routeReviewModerationWorkflowIDRecord) error {
	_, err := s.client.CountPrescriptions(ctx, &prescriptionsv1.CountPrescriptionsRequest{Filter: &prescriptionsv1.CountPrescriptionsRequest_Filter{OwnerId: rec.CorrelationID}, OrderBy: rec.ReviewModerationID, Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}

// routeReviewModerationWorkflowIDReturnLabelApproval passes records to acme.returns.v1.ReturnLabelApprovalService.
type routeReviewModerationWorkflowIDReturnLabelApproval struct {
	client returnsv1.ReturnLabelApprovalServiceClient
}

func (s routeReviewModerationWorkflowIDReturnLabelApproval) Forward(ctx context.Context, rec routeReviewModerationWorkflowIDRecord) error {
	_, err := s.client.DelegateReturnLabelApproval(ctx, &returnsv1.DelegateReturnLabelApprovalRequest{ReturnLabel: &returnsv1.ReturnLabel{ReturnLabelId: rec.ReviewModerationID}, Details: &returnsv1.DelegateReturnLabelApprovalRequest_Details{ApproverEmail: rec.CorrelationID}})
	return err
}
