package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// relayWatchlistExpiryID reads acme.fraud.v1.WatchlistLifecycleService/ScheduleWatchlistExpiry and hands what it keeps to acme.subscriptions.v1.UsageRecordApprovalService.
func relayWatchlistExpiryID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := fraudv1.NewWatchlistLifecycleServiceClient(conn)
	resp, err := upstream.ScheduleWatchlistExpiry(ctx, &fraudv1.ScheduleWatchlistExpiryRequest{WatchlistId: "current-relay-watchlist-expiry-id"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.WatchlistLifecycleService/ScheduleWatchlistExpiry: %w", err)
	}
	entry := relayWatchlistExpiryIDRecord{
		ParentID:      resp.GetWatchlist().GetParentId(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Message:       text.Normalize(resp.GetOutcome().GetMessage()),
	}
	return relayWatchlistExpiryIDUsageRecordApproval{client: subscriptionsv1.NewUsageRecordApprovalServiceClient(conn)}.Push(ctx, entry)
}

// relayWatchlistExpiryIDRecord is what relayWatchlistExpiryID keeps of each ScheduleWatchlistExpiry response.
type relayWatchlistExpiryIDRecord struct {
	ParentID      string
	CorrelationID string
	Message       string
}

// relayWatchlistExpiryIDUsageRecordApproval writes records to acme.subscriptions.v1.UsageRecordApprovalService.
type relayWatchlistExpiryIDUsageRecordApproval struct {
	client subscriptionsv1.UsageRecordApprovalServiceClient
}

func (s relayWatchlistExpiryIDUsageRecordApproval) Push(ctx context.Context, rec relayWatchlistExpiryIDRecord) error {
	_, err := s.client.CommentUsageRecordApproval(ctx, &subscriptionsv1.CommentUsageRecordApprovalRequest{UsageRecordId: rec.Message, UsageRecord: &subscriptionsv1.UsageRecord{UsageRecordId: rec.ParentID}, Details: &subscriptionsv1.CommentUsageRecordApprovalRequest_Details{Comment: rec.CorrelationID}})
	return err
}
