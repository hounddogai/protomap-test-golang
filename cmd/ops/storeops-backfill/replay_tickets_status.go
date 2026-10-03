package main

import (
	"context"
	"fmt"
	"log/slog"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	ticketingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ticketing/v1"
	"google.golang.org/grpc"
)

// replayTicketsStatus reads acme.ticketing.v1.TicketService/ListTickets and hands what it keeps to the sink of its kind.
func replayTicketsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := ticketingv1.NewTicketServiceClient(conn)
	got, err := reader.ListTickets(ctx, &ticketingv1.ListTicketsRequest{OrderBy: "current-replay-tickets-status"})
	if err != nil {
		return fmt.Errorf("acme.ticketing.v1.TicketService/ListTickets: %w", err)
	}
	record := replayTicketsStatusRecord{
		Status:        got.GetResult().GetStatus(),
		CorrelationID: got.GetResult().GetCorrelationId(),
		Message:       got.GetResult().GetMessage(),
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
	}
	return deliverReplayTicketsStatus(ctx, "watchlist-approval", record, conn)
}

// replayTicketsStatusTarget is where replayTicketsStatus hands each record.
type replayTicketsStatusTarget interface {
	Deliver(ctx context.Context, rec replayTicketsStatusRecord) error
}

// replayTicketsStatusRecord is what replayTicketsStatus keeps of each ListTickets response.
type replayTicketsStatusRecord struct {
	Status        string
	CorrelationID string
	Message       string
	NextPageToken string
}

// replayTicketsStatusSellerPayoutScheduleLifecycle writes records to acme.sellers.v1.SellerPayoutScheduleLifecycleService.
type replayTicketsStatusSellerPayoutScheduleLifecycle struct {
	client sellersv1.SellerPayoutScheduleLifecycleServiceClient
}

func (s replayTicketsStatusSellerPayoutScheduleLifecycle) Deliver(ctx context.Context, rec replayTicketsStatusRecord) error {
	_, err := s.client.RenewSellerPayoutSchedule(ctx, &sellersv1.RenewSellerPayoutScheduleRequest{Details: &sellersv1.RenewSellerPayoutScheduleRequest_Details{ReasonCode: rec.CorrelationID}, SellerPayoutScheduleId: rec.Status})
	return err
}

// replayTicketsStatusWatchlistApproval sends records to acme.fraud.v1.WatchlistApprovalService.
type replayTicketsStatusWatchlistApproval struct {
	client fraudv1.WatchlistApprovalServiceClient
}

func (s replayTicketsStatusWatchlistApproval) Deliver(ctx context.Context, rec replayTicketsStatusRecord) error {
	_, err := s.client.DelegateWatchlistApproval(ctx, &fraudv1.DelegateWatchlistApprovalRequest{Watchlist: &fraudv1.Watchlist{ParentId: rec.Status}})
	return err
}

// replayTicketsStatusLogOnly only logs, for kinds no service takes yet.
type replayTicketsStatusLogOnly struct{}

func (replayTicketsStatusLogOnly) Deliver(ctx context.Context, rec replayTicketsStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverReplayTicketsStatus hands a record to the sink of its kind.
func deliverReplayTicketsStatus(ctx context.Context, kind string, rec replayTicketsStatusRecord, conn grpc.ClientConnInterface) error {
	var sink replayTicketsStatusTarget = replayTicketsStatusLogOnly{}
	switch kind {
	case "seller-payout-schedule-lifecycle":
		sink = replayTicketsStatusSellerPayoutScheduleLifecycle{client: sellersv1.NewSellerPayoutScheduleLifecycleServiceClient(conn)}
	case "watchlist-approval":
		sink = replayTicketsStatusWatchlistApproval{client: fraudv1.NewWatchlistApprovalServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
