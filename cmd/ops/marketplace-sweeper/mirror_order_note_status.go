package main

import (
	"context"
	"fmt"
	"os"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"google.golang.org/grpc"
)

// mirrorOrderNoteStatus reads acme.orders.v1.OrderNoteLifecycleService/SuspendOrderNote and hands what it keeps to the sink of its kind.
func mirrorOrderNoteStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := ordersv1.NewOrderNoteLifecycleServiceClient(conn)
	found, err := reader.SuspendOrderNote(ctx, &ordersv1.SuspendOrderNoteRequest{OrderNoteId: "live-mirror-order-note-status"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderNoteLifecycleService/SuspendOrderNote: %w", err)
	}
	rec := mirrorOrderNoteStatusRecord{
		Status:        found.GetResult().GetStatus(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Message:       found.GetResult().GetMessage(),
	}
	sinks := map[string]mirrorOrderNoteStatusSink{
		"saved-list-approval":   mirrorOrderNoteStatusSavedListApproval{client: cartv1.NewSavedListApprovalServiceClient(conn)},
		"subscription-approval": mirrorOrderNoteStatusSubscriptionApproval{client: subscriptionsv1.NewSubscriptionApprovalServiceClient(conn)},
		"packing-slip-workflow": mirrorOrderNoteStatusPackingSlipWorkflow{client: fulfillmentv1.NewPackingSlipWorkflowServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("MIRROR_ORDER_NOTE_STATUS_TARGET")]
	if !ok {
		return nil
	}
	return sink.Apply(ctx, rec)
}

// mirrorOrderNoteStatusSink is where mirrorOrderNoteStatus hands each record.
type mirrorOrderNoteStatusSink interface {
	Apply(ctx context.Context, rec mirrorOrderNoteStatusRecord) error
}

// mirrorOrderNoteStatusRecord is what mirrorOrderNoteStatus keeps of each SuspendOrderNote response.
type mirrorOrderNoteStatusRecord struct {
	Status        string
	CorrelationID string
	Message       string
}

// mirrorOrderNoteStatusSavedListApproval sends records to acme.cart.v1.SavedListApprovalService.
type mirrorOrderNoteStatusSavedListApproval struct {
	client cartv1.SavedListApprovalServiceClient
}

func (s mirrorOrderNoteStatusSavedListApproval) Apply(ctx context.Context, rec mirrorOrderNoteStatusRecord) error {
	_, err := s.client.SubmitSavedList(ctx, &cartv1.SubmitSavedListRequest{Details: &cartv1.SubmitSavedListRequest_Details{ApproverEmail: rec.Message}, SavedList: &cartv1.SavedList{SavedListId: rec.Status}})
	return err
}

// mirrorOrderNoteStatusSubscriptionApproval writes records to acme.subscriptions.v1.SubscriptionApprovalService.
type mirrorOrderNoteStatusSubscriptionApproval struct {
	client subscriptionsv1.SubscriptionApprovalServiceClient
}

func (s mirrorOrderNoteStatusSubscriptionApproval) Apply(ctx context.Context, rec mirrorOrderNoteStatusRecord) error {
	_, err := s.client.DelegateSubscriptionApproval(ctx, &subscriptionsv1.DelegateSubscriptionApprovalRequest{Reason: rec.Status, Subscription: &subscriptionsv1.Subscription{CurrencyCode: rec.CorrelationID}, Details: &subscriptionsv1.DelegateSubscriptionApprovalRequest_Details{Comment: rec.Message}})
	return err
}

// mirrorOrderNoteStatusPackingSlipWorkflow sends records to acme.fulfillment.v1.PackingSlipWorkflowService.
type mirrorOrderNoteStatusPackingSlipWorkflow struct {
	client fulfillmentv1.PackingSlipWorkflowServiceClient
}

func (s mirrorOrderNoteStatusPackingSlipWorkflow) Apply(ctx context.Context, rec mirrorOrderNoteStatusRecord) error {
	_, err := s.client.ListPackingSlipWorkflows(ctx, &fulfillmentv1.ListPackingSlipWorkflowsRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}, OrderBy: rec.Status, Filter: &fulfillmentv1.ListPackingSlipWorkflowsRequest_Filter{Region: rec.Message}})
	return err
}
