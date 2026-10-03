package main

import (
	"context"
	"fmt"
	"log/slog"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffPendingStorageBinsMessage reads acme.warehousing.v1.StorageBinApprovalService/ListPendingStorageBins and hands what it keeps to the sink of its kind.
func handOffPendingStorageBinsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := warehousingv1.NewStorageBinApprovalServiceClient(conn)
	resp, err := origin.ListPendingStorageBins(ctx, &warehousingv1.ListPendingStorageBinsRequest{OrderBy: "current-hand-off-pending-storage-bins-message"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.StorageBinApprovalService/ListPendingStorageBins: %w", err)
	}
	record := handOffPendingStorageBinsMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
	}
	return deliverHandOffPendingStorageBinsMessage(ctx, "usage-record-approval", record, conn)
}

// handOffPendingStorageBinsMessageWriter is where handOffPendingStorageBinsMessage hands each record.
type handOffPendingStorageBinsMessageWriter interface {
	Send(ctx context.Context, rec handOffPendingStorageBinsMessageRecord) error
}

// handOffPendingStorageBinsMessageRecord is what handOffPendingStorageBinsMessage keeps of each ListPendingStorageBins response.
type handOffPendingStorageBinsMessageRecord struct {
	Message       string
	CorrelationID string
}

// handOffPendingStorageBinsMessageUsageRecordApproval passes records to acme.subscriptions.v1.UsageRecordApprovalService.
type handOffPendingStorageBinsMessageUsageRecordApproval struct {
	client subscriptionsv1.UsageRecordApprovalServiceClient
}

func (s handOffPendingStorageBinsMessageUsageRecordApproval) Send(ctx context.Context, rec handOffPendingStorageBinsMessageRecord) error {
	_, err := s.client.RecallUsageRecord(ctx, &subscriptionsv1.RecallUsageRecordRequest{Details: &subscriptionsv1.RecallUsageRecordRequest_Details{ApproverEmail: rec.Message}, UsageRecord: &subscriptionsv1.UsageRecord{UsageRecordId: rec.CorrelationID}})
	return err
}

// handOffPendingStorageBinsMessageBackorderSync writes records to acme.orders.v1.BackorderSyncService.
type handOffPendingStorageBinsMessageBackorderSync struct {
	client ordersv1.BackorderSyncServiceClient
}

func (s handOffPendingStorageBinsMessageBackorderSync) Send(ctx context.Context, rec handOffPendingStorageBinsMessageRecord) error {
	_, err := s.client.ResolveBackorderConflict(ctx, &ordersv1.ResolveBackorderConflictRequest{BackorderId: rec.Message})
	return err
}

// handOffPendingStorageBinsMessageLogOnly only logs, for kinds no service takes yet.
type handOffPendingStorageBinsMessageLogOnly struct{}

func (handOffPendingStorageBinsMessageLogOnly) Send(ctx context.Context, rec handOffPendingStorageBinsMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverHandOffPendingStorageBinsMessage hands a record to the sink of its kind.
func deliverHandOffPendingStorageBinsMessage(ctx context.Context, kind string, rec handOffPendingStorageBinsMessageRecord, conn grpc.ClientConnInterface) error {
	var sink handOffPendingStorageBinsMessageWriter = handOffPendingStorageBinsMessageLogOnly{}
	switch kind {
	case "usage-record-approval":
		sink = handOffPendingStorageBinsMessageUsageRecordApproval{client: subscriptionsv1.NewUsageRecordApprovalServiceClient(conn)}
	case "backorder-sync":
		sink = handOffPendingStorageBinsMessageBackorderSync{client: ordersv1.NewBackorderSyncServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
