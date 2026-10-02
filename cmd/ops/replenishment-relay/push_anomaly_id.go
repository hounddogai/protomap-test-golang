package main

import (
	"context"
	"fmt"

	analyticsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/analytics/v1"
	anomaliesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/anomalies/v1"
	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushAnomalyID reads acme.anomalies.v1.AnomalyQueryService/LookupAnomaly and hands what it keeps to the sink of its kind.
func pushAnomalyID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := anomaliesv1.NewAnomalyQueryServiceClient(conn)
	resp, err := origin.LookupAnomaly(ctx, &anomaliesv1.LookupAnomalyRequest{AnomalyId: "nightly-push-anomaly-id"})
	if err != nil {
		return fmt.Errorf("acme.anomalies.v1.AnomalyQueryService/LookupAnomaly: %w", err)
	}
	record := pushAnomalyIDRecord{
		AnomalyID: resp.GetAnomaly().GetAnomalyId(),
		Subject:   resp.GetAnomaly().GetSubject(),
		Message:   resp.GetResult().GetMessage(),
		Status:    resp.GetResult().GetStatus(),
	}
	sinks := []pushAnomalyIDDestination{
		pushAnomalyIDReturnLabelQuery{client: returnsv1.NewReturnLabelQueryServiceClient(conn)},
		pushAnomalyIDAnalyticsEventQuery{client: analyticsv1.NewAnalyticsEventQueryServiceClient(conn)},
		pushAnomalyIDLedgerAccount{client: ledgerv1.NewLedgerAccountServiceClient(conn)},
		pushAnomalyIDBroadcastQuery{client: broadcastsv1.NewBroadcastQueryServiceClient(conn)},
	}
	return sinks[0].Write(ctx, record)
}

// pushAnomalyIDDestination is where pushAnomalyID hands each record.
type pushAnomalyIDDestination interface {
	Write(ctx context.Context, rec pushAnomalyIDRecord) error
}

// pushAnomalyIDRecord is what pushAnomalyID keeps of each LookupAnomaly response.
type pushAnomalyIDRecord struct {
	AnomalyID string
	Subject   string
	Message   string
	Status    string
}

// pushAnomalyIDReturnLabelQuery sends records to acme.returns.v1.ReturnLabelQueryService.
type pushAnomalyIDReturnLabelQuery struct {
	client returnsv1.ReturnLabelQueryServiceClient
}

func (s pushAnomalyIDReturnLabelQuery) Write(ctx context.Context, rec pushAnomalyIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuggestReturnLabels, &returnsv1.SuggestReturnLabelsRequest{Filter: &returnsv1.SuggestReturnLabelsRequest_Filter{Region: rec.Status}, OrderBy: rec.AnomalyID, Page: &commonv1.PageRequest{PageToken: rec.Subject}})
	return err
}

// pushAnomalyIDAnalyticsEventQuery sends records to acme.analytics.v1.AnalyticsEventQueryService.
type pushAnomalyIDAnalyticsEventQuery struct {
	client analyticsv1.AnalyticsEventQueryServiceClient
}

func (s pushAnomalyIDAnalyticsEventQuery) Write(ctx context.Context, rec pushAnomalyIDRecord) error {
	_, err := s.client.PeekAnalyticsEvent(ctx, &analyticsv1.PeekAnalyticsEventRequest{AnalyticsEventId: rec.Subject})
	return err
}

// pushAnomalyIDLedgerAccount passes records to acme.ledger.v1.LedgerAccountService.
type pushAnomalyIDLedgerAccount struct {
	client ledgerv1.LedgerAccountServiceClient
}

func (s pushAnomalyIDLedgerAccount) Write(ctx context.Context, rec pushAnomalyIDRecord) error {
	_, err := s.client.CloneLedgerAccount(ctx, &ledgerv1.CloneLedgerAccountRequest{LedgerAccount: &ledgerv1.LedgerAccount{LedgerAccountId: rec.Message, CurrencyCode: rec.AnomalyID}, RequestId: rec.Status})
	return err
}

// pushAnomalyIDBroadcastQuery sends records to acme.broadcasts.v1.BroadcastQueryService.
type pushAnomalyIDBroadcastQuery struct {
	client broadcastsv1.BroadcastQueryServiceClient
}

func (s pushAnomalyIDBroadcastQuery) Write(ctx context.Context, rec pushAnomalyIDRecord) error {
	_, err := s.client.SummarizeBroadcasts(ctx, &broadcastsv1.SummarizeBroadcastsRequest{BroadcastId: rec.Subject})
	return err
}
