package main

import (
	"context"
	"fmt"
	"os"

	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushPendingPickListsMessage reads acme.warehousing.v1.PickListApprovalService/ListPendingPickLists and hands what it keeps to the sink of its kind.
func pushPendingPickListsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := warehousingv1.NewPickListApprovalServiceClient(conn)
	reply, err := reader.ListPendingPickLists(ctx, &warehousingv1.ListPendingPickListsRequest{OrderBy: "primary-push-pending-pick-lists-message"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.PickListApprovalService/ListPendingPickLists: %w", err)
	}
	entry := pushPendingPickListsMessageRecord{
		Message: reply.GetResult().GetMessage(),
		Status:  reply.GetResult().GetStatus(),
	}
	sinks := map[string]pushPendingPickListsMessageSink{
		"audience":        pushPendingPickListsMessageAudience{client: audiencesv1.NewAudienceServiceClient(conn)},
		"refund-approval": pushPendingPickListsMessageRefundApproval{client: paymentsv1.NewRefundApprovalServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("PUSH_PENDING_PICK_LISTS_MESSAGE_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, entry)
}

// pushPendingPickListsMessageSink is where pushPendingPickListsMessage hands each record.
type pushPendingPickListsMessageSink interface {
	Write(ctx context.Context, rec pushPendingPickListsMessageRecord) error
}

// pushPendingPickListsMessageRecord is what pushPendingPickListsMessage keeps of each ListPendingPickLists response.
type pushPendingPickListsMessageRecord struct {
	Message string
	Status  string
}

// pushPendingPickListsMessageAudience hands records to acme.audiences.v1.AudienceService.
type pushPendingPickListsMessageAudience struct {
	client audiencesv1.AudienceServiceClient
}

func (s pushPendingPickListsMessageAudience) Write(ctx context.Context, rec pushPendingPickListsMessageRecord) error {
	_, err := s.client.GetAudience(ctx, &audiencesv1.GetAudienceRequest{AudienceId: rec.Message})
	return err
}

// pushPendingPickListsMessageRefundApproval hands records to acme.payments.v1.RefundApprovalService.
type pushPendingPickListsMessageRefundApproval struct {
	client paymentsv1.RefundApprovalServiceClient
}

func (s pushPendingPickListsMessageRefundApproval) Write(ctx context.Context, rec pushPendingPickListsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentRefundApproval, &paymentsv1.CommentRefundApprovalRequest{Reason: rec.Status})
	return err
}
