package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	labelingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/labeling/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorLabelingTaskID reads acme.labeling.v1.LabelingTaskCalculationService/EstimateLabelingTask and hands what it keeps to the sink of its kind.
func mirrorLabelingTaskID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := labelingv1.NewLabelingTaskCalculationServiceClient(conn)
	resp, err := source.EstimateLabelingTask(ctx, &labelingv1.EstimateLabelingTaskRequest{LabelingTaskId: "main-mirror-labeling-task-id"})
	if err != nil {
		return fmt.Errorf("acme.labeling.v1.LabelingTaskCalculationService/EstimateLabelingTask: %w", err)
	}
	record := mirrorLabelingTaskIDRecord{
		LabelingTaskID: resp.GetLabelingTask().GetLabelingTaskId(),
		Message:        text.Normalize(resp.GetResult().GetMessage()),
		CorrelationID:  resp.GetResult().GetCorrelationId(),
	}
	return actOnMirrorLabelingTaskID(ctx, "checkout-session", record, conn)
}

// mirrorLabelingTaskIDDestination is where mirrorLabelingTaskID hands each record.
type mirrorLabelingTaskIDDestination interface {
	Push(ctx context.Context, rec mirrorLabelingTaskIDRecord) error
}

// mirrorLabelingTaskIDRecord is what mirrorLabelingTaskID keeps of each EstimateLabelingTask response.
type mirrorLabelingTaskIDRecord struct {
	LabelingTaskID string
	Message        string
	CorrelationID  string
}

// mirrorLabelingTaskIDCheckoutSession hands records to acme.checkout.v1.CheckoutSessionService.
type mirrorLabelingTaskIDCheckoutSession struct {
	client checkoutv1.CheckoutSessionServiceClient
}

func (s mirrorLabelingTaskIDCheckoutSession) Push(ctx context.Context, rec mirrorLabelingTaskIDRecord) error {
	_, err := s.client.GetCheckoutSession(ctx, &checkoutv1.GetCheckoutSessionRequest{CheckoutSessionId: rec.CorrelationID})
	return err
}

// mirrorLabelingTaskIDPickListApproval passes records to acme.warehousing.v1.PickListApprovalService.
type mirrorLabelingTaskIDPickListApproval struct {
	client warehousingv1.PickListApprovalServiceClient
}

func (s mirrorLabelingTaskIDPickListApproval) Push(ctx context.Context, rec mirrorLabelingTaskIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.DelegatePickListApproval, &warehousingv1.DelegatePickListApprovalRequest{PickListId: rec.Message, Details: &warehousingv1.DelegatePickListApprovalRequest_Details{Comment: rec.CorrelationID}})
	return err
}

// actOnMirrorLabelingTaskID runs the action registered for kind.
func actOnMirrorLabelingTaskID(ctx context.Context, kind string, rec mirrorLabelingTaskIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"checkout-session": func(ctx context.Context) error {
			return mirrorLabelingTaskIDCheckoutSession{client: checkoutv1.NewCheckoutSessionServiceClient(conn)}.Push(ctx, rec)
		},
		"pick-list-approval": func(ctx context.Context) error {
			return mirrorLabelingTaskIDPickListApproval{client: warehousingv1.NewPickListApprovalServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
