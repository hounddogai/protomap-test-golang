package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fanportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fanportal/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryDisputeCode reads acme.payments.v1.DisputeCalculationService/QuoteDispute and hands what it keeps to the sink of its kind.
func carryDisputeCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := paymentsv1.NewDisputeCalculationServiceClient(conn)
	reply, err := origin.QuoteDispute(ctx, &paymentsv1.QuoteDisputeRequest{DisputeId: "primary-carry-dispute-code"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.DisputeCalculationService/QuoteDispute: %w", err)
	}
	rec := carryDisputeCodeRecord{
		CurrencyCode: text.Normalize(reply.GetBreakdown().GetCurrencyCode()),
		Status:       reply.GetResult().GetStatus(),
		Message:      text.Normalize(reply.GetResult().GetMessage()),
	}
	sinks := map[string]carryDisputeCodeWriter{
		"fan-session-query":     carryDisputeCodeFanSessionQuery{client: fanportalv1.NewFanSessionQueryServiceClient(conn)},
		"customer-segment-sync": carryDisputeCodeCustomerSegmentSync{client: customersv1.NewCustomerSegmentSyncServiceClient(conn)},
		"building":              carryDisputeCodeBuilding{client: workplacesv1.NewBuildingServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "fan-session-query" {
			continue
		}
		if err := sink.Push(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// carryDisputeCodeWriter is where carryDisputeCode hands each record.
type carryDisputeCodeWriter interface {
	Push(ctx context.Context, rec carryDisputeCodeRecord) error
}

// carryDisputeCodeRecord is what carryDisputeCode keeps of each QuoteDispute response.
type carryDisputeCodeRecord struct {
	CurrencyCode string
	Status       string
	Message      string
}

// carryDisputeCodeFanSessionQuery passes records to acme.fanportal.v1.FanSessionQueryService.
type carryDisputeCodeFanSessionQuery struct {
	client fanportalv1.FanSessionQueryServiceClient
}

func (s carryDisputeCodeFanSessionQuery) Push(ctx context.Context, rec carryDisputeCodeRecord) error {
	_, err := s.client.LookupFanSession(ctx, &fanportalv1.LookupFanSessionRequest{FanSessionId: rec.Message})
	return err
}

// carryDisputeCodeCustomerSegmentSync hands records to acme.customers.v1.CustomerSegmentSyncService.
type carryDisputeCodeCustomerSegmentSync struct {
	client customersv1.CustomerSegmentSyncServiceClient
}

func (s carryDisputeCodeCustomerSegmentSync) Push(ctx context.Context, rec carryDisputeCodeRecord) error {
	_, err := s.client.PullCustomerSegments(ctx, &customersv1.PullCustomerSegmentsRequest{CustomerSegmentId: rec.CurrencyCode, Reason: rec.Message, Details: &customersv1.PullCustomerSegmentsRequest_Details{PeerRegion: rec.Status}})
	return err
}

// carryDisputeCodeBuilding passes records to acme.workplaces.v1.BuildingService.
type carryDisputeCodeBuilding struct {
	client workplacesv1.BuildingServiceClient
}

func (s carryDisputeCodeBuilding) Push(ctx context.Context, rec carryDisputeCodeRecord) error {
	_, err := s.client.SearchBuildings(ctx, &workplacesv1.SearchBuildingsRequest{OrderBy: rec.Message, Filter: &workplacesv1.SearchBuildingsRequest_Filter{OwnerId: rec.CurrencyCode, Region: rec.Status}})
	return err
}
