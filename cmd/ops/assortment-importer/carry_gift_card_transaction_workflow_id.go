package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	labelingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/labeling/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryGiftCardTransactionWorkflowID reads acme.giftcards.v1.GiftCardTransactionWorkflowService/ResumeGiftCardTransactionWorkflow and hands what it keeps to the sink of its kind.
func carryGiftCardTransactionWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := giftcardsv1.NewGiftCardTransactionWorkflowServiceClient(conn)
	found, err := source.ResumeGiftCardTransactionWorkflow(ctx, &giftcardsv1.ResumeGiftCardTransactionWorkflowRequest{Reason: "nightly-carry-gift-card-transaction-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardTransactionWorkflowService/ResumeGiftCardTransactionWorkflow: %w", err)
	}
	record := carryGiftCardTransactionWorkflowIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		Message:       found.GetOutcome().GetMessage(),
		ReferenceID:   found.GetOutcome().GetReferenceId(),
	}
	sinks := map[string]carryGiftCardTransactionWorkflowIDSink{
		"partner-order-workflow": carryGiftCardTransactionWorkflowIDPartnerOrderWorkflow{client: partnerapiv1.NewPartnerOrderWorkflowServiceClient(conn)},
		"labeling-task":          carryGiftCardTransactionWorkflowIDLabelingTask{client: labelingv1.NewLabelingTaskServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "partner-order-workflow" {
			continue
		}
		if err := sink.Apply(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// carryGiftCardTransactionWorkflowIDSink is where carryGiftCardTransactionWorkflowID hands each record.
type carryGiftCardTransactionWorkflowIDSink interface {
	Apply(ctx context.Context, rec carryGiftCardTransactionWorkflowIDRecord) error
}

// carryGiftCardTransactionWorkflowIDRecord is what carryGiftCardTransactionWorkflowID keeps of each ResumeGiftCardTransactionWorkflow response.
type carryGiftCardTransactionWorkflowIDRecord struct {
	CorrelationID string
	Message       string
	ReferenceID   string
}

// carryGiftCardTransactionWorkflowIDPartnerOrderWorkflow hands records to acme.partnerapi.v1.PartnerOrderWorkflowService.
type carryGiftCardTransactionWorkflowIDPartnerOrderWorkflow struct {
	client partnerapiv1.PartnerOrderWorkflowServiceClient
}

func (s carryGiftCardTransactionWorkflowIDPartnerOrderWorkflow) Apply(ctx context.Context, rec carryGiftCardTransactionWorkflowIDRecord) error {
	_, err := s.client.PausePartnerOrderWorkflow(ctx, &partnerapiv1.PausePartnerOrderWorkflowRequest{PartnerOrderId: rec.Message, PartnerOrder: &partnerapiv1.PartnerOrder{PartnerOrderId: rec.CorrelationID}, Reason: rec.ReferenceID})
	return err
}

// carryGiftCardTransactionWorkflowIDLabelingTask sends records to acme.labeling.v1.LabelingTaskService.
type carryGiftCardTransactionWorkflowIDLabelingTask struct {
	client labelingv1.LabelingTaskServiceClient
}

func (s carryGiftCardTransactionWorkflowIDLabelingTask) Apply(ctx context.Context, rec carryGiftCardTransactionWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListLabelingTasks, &labelingv1.ListLabelingTasksRequest{OrderBy: rec.CorrelationID, Filter: &labelingv1.ListLabelingTasksRequest_Filter{Query: rec.ReferenceID, Region: rec.Message}})
	return err
}
