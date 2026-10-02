package main

import (
	"context"
	"fmt"

	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorCollectionApprovalStatusMessage reads acme.merchandising.v1.CollectionApprovalService/GetCollectionApprovalStatus and hands what it keeps to the sink of its kind.
func mirrorCollectionApprovalStatusMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := merchandisingv1.NewCollectionApprovalServiceClient(conn)
	resp, err := upstream.GetCollectionApprovalStatus(ctx, &merchandisingv1.GetCollectionApprovalStatusRequest{CollectionId: "live-mirror-collection-approval-status-message"})
	if err != nil {
		return fmt.Errorf("acme.merchandising.v1.CollectionApprovalService/GetCollectionApprovalStatus: %w", err)
	}
	entry := mirrorCollectionApprovalStatusMessageRecord{
		Message:      resp.GetResult().GetMessage(),
		ParentID:     resp.GetCollection().GetParentId(),
		CollectionID: text.Normalize(resp.GetCollection().GetCollectionId()),
		Name:         resp.GetCollection().GetName(),
	}
	sinks := map[string]mirrorCollectionApprovalStatusMessageWriter{
		"inspection-workflow":   mirrorCollectionApprovalStatusMessageInspectionWorkflow{client: returnsv1.NewInspectionWorkflowServiceClient(conn)},
		"promotion-calculation": mirrorCollectionApprovalStatusMessagePromotionCalculation{client: promotionsv1.NewPromotionCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "inspection-workflow" {
			continue
		}
		if err := sink.Send(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// mirrorCollectionApprovalStatusMessageWriter is where mirrorCollectionApprovalStatusMessage hands each record.
type mirrorCollectionApprovalStatusMessageWriter interface {
	Send(ctx context.Context, rec mirrorCollectionApprovalStatusMessageRecord) error
}

// mirrorCollectionApprovalStatusMessageRecord is what mirrorCollectionApprovalStatusMessage keeps of each GetCollectionApprovalStatus response.
type mirrorCollectionApprovalStatusMessageRecord struct {
	Message      string
	ParentID     string
	CollectionID string
	Name         string
}

// mirrorCollectionApprovalStatusMessageInspectionWorkflow hands records to acme.returns.v1.InspectionWorkflowService.
type mirrorCollectionApprovalStatusMessageInspectionWorkflow struct {
	client returnsv1.InspectionWorkflowServiceClient
}

func (s mirrorCollectionApprovalStatusMessageInspectionWorkflow) Send(ctx context.Context, rec mirrorCollectionApprovalStatusMessageRecord) error {
	_, err := s.client.ResumeInspectionWorkflow(ctx, &returnsv1.ResumeInspectionWorkflowRequest{Inspection: &returnsv1.Inspection{Subject: rec.ParentID}, Details: &returnsv1.ResumeInspectionWorkflowRequest_Details{InitiatedBy: rec.Message}, Reason: rec.Name})
	return err
}

// mirrorCollectionApprovalStatusMessagePromotionCalculation writes records to acme.promotions.v1.PromotionCalculationService.
type mirrorCollectionApprovalStatusMessagePromotionCalculation struct {
	client promotionsv1.PromotionCalculationServiceClient
}

func (s mirrorCollectionApprovalStatusMessagePromotionCalculation) Send(ctx context.Context, rec mirrorCollectionApprovalStatusMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetPromotionRates, &promotionsv1.GetPromotionRatesRequest{PromotionId: rec.ParentID})
	return err
}
