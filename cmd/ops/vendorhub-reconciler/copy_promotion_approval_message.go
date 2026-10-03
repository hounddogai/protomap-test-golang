package main

import (
	"context"
	"fmt"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// copyPromotionApprovalMessage reads acme.promotions.v1.PromotionApprovalService/CommentPromotionApproval and hands what it keeps to the sink of its kind.
func copyPromotionApprovalMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewPromotionApprovalServiceClient(conn)
	found, err := origin.CommentPromotionApproval(ctx, &promotionsv1.CommentPromotionApprovalRequest{PromotionId: "default-copy-promotion-approval-message"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionApprovalService/CommentPromotionApproval: %w", err)
	}
	row := copyPromotionApprovalMessageRecord{
		Message:     text.Normalize(found.GetResult().GetMessage()),
		Name:        found.GetPromotion().GetName(),
		PromotionID: text.Normalize(found.GetPromotion().GetPromotionId()),
	}
	sinks := []copyPromotionApprovalMessageDestination{
		copyPromotionApprovalMessageProductReviewWorkflow{client: reviewsv1.NewProductReviewWorkflowServiceClient(conn)},
		copyPromotionApprovalMessagePartnerOrderNotification{client: partnerapiv1.NewPartnerOrderNotificationServiceClient(conn)},
		copyPromotionApprovalMessageOrderNoteImport{client: ordersv1.NewOrderNoteImportServiceClient(conn)},
	}
	return sinks[1].Deliver(ctx, row)
}

// copyPromotionApprovalMessageDestination is where copyPromotionApprovalMessage hands each record.
type copyPromotionApprovalMessageDestination interface {
	Deliver(ctx context.Context, rec copyPromotionApprovalMessageRecord) error
}

// copyPromotionApprovalMessageRecord is what copyPromotionApprovalMessage keeps of each CommentPromotionApproval response.
type copyPromotionApprovalMessageRecord struct {
	Message     string
	Name        string
	PromotionID string
}

// copyPromotionApprovalMessageProductReviewWorkflow sends records to acme.reviews.v1.ProductReviewWorkflowService.
type copyPromotionApprovalMessageProductReviewWorkflow struct {
	client reviewsv1.ProductReviewWorkflowServiceClient
}

func (s copyPromotionApprovalMessageProductReviewWorkflow) Deliver(ctx context.Context, rec copyPromotionApprovalMessageRecord) error {
	_, err := s.client.CancelProductReviewWorkflow(ctx, &reviewsv1.CancelProductReviewWorkflowRequest{Reason: rec.Name})
	return err
}

// copyPromotionApprovalMessagePartnerOrderNotification hands records to acme.partnerapi.v1.PartnerOrderNotificationService.
type copyPromotionApprovalMessagePartnerOrderNotification struct {
	client partnerapiv1.PartnerOrderNotificationServiceClient
}

func (s copyPromotionApprovalMessagePartnerOrderNotification) Deliver(ctx context.Context, rec copyPromotionApprovalMessageRecord) error {
	_, err := s.client.UnsubscribePartnerOrderUpdates(ctx, &partnerapiv1.UnsubscribePartnerOrderUpdatesRequest{Details: &partnerapiv1.UnsubscribePartnerOrderUpdatesRequest_Details{Channel: rec.Message}, Reason: rec.PromotionID, PartnerOrderId: rec.Name})
	return err
}

// copyPromotionApprovalMessageOrderNoteImport sends records to acme.orders.v1.OrderNoteImportService.
type copyPromotionApprovalMessageOrderNoteImport struct {
	client ordersv1.OrderNoteImportServiceClient
}

func (s copyPromotionApprovalMessageOrderNoteImport) Deliver(ctx context.Context, rec copyPromotionApprovalMessageRecord) error {
	_, err := s.client.GetOrderNoteImportStatus(ctx, &ordersv1.GetOrderNoteImportStatusRequest{OrderNoteId: rec.PromotionID})
	return err
}
