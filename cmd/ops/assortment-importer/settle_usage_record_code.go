package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	toursv1 "github.com/hounddogai/protomap-test-golang/gen/acme/tours/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleUsageRecordCode reads acme.subscriptions.v1.UsageRecordValidationService/ScoreUsageRecord and hands what it keeps to the sink of its kind.
func settleUsageRecordCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := subscriptionsv1.NewUsageRecordValidationServiceClient(conn)
	resp, err := upstream.ScoreUsageRecord(ctx, &subscriptionsv1.ScoreUsageRecordRequest{Reason: "primary-settle-usage-record-code"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.UsageRecordValidationService/ScoreUsageRecord: %w", err)
	}
	entry := settleUsageRecordCodeRecord{
		CurrencyCode: text.Normalize(resp.GetBreakdown().GetCurrencyCode()),
		Message:      resp.GetResult().GetMessage(),
		Kind:         resp.GetUsageRecord().GetKind(),
	}
	registry := map[string]settleUsageRecordCodeSink{}
	for _, entry := range []struct {
		kind string
		sink settleUsageRecordCodeSink
	}{
		{"customer-segment-calculation", settleUsageRecordCodeCustomerSegmentCalculation{client: customersv1.NewCustomerSegmentCalculationServiceClient(conn)}},
		{"tour-query", settleUsageRecordCodeTourQuery{client: toursv1.NewTourQueryServiceClient(conn)}},
		{"seller-query", settleUsageRecordCodeSellerQuery{client: sellersv1.NewSellerQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["seller-query"].Deliver(ctx, entry)
}

// settleUsageRecordCodeSink is where settleUsageRecordCode hands each record.
type settleUsageRecordCodeSink interface {
	Deliver(ctx context.Context, rec settleUsageRecordCodeRecord) error
}

// settleUsageRecordCodeRecord is what settleUsageRecordCode keeps of each ScoreUsageRecord response.
type settleUsageRecordCodeRecord struct {
	CurrencyCode string
	Message      string
	Kind         string
}

// settleUsageRecordCodeCustomerSegmentCalculation hands records to acme.customers.v1.CustomerSegmentCalculationService.
type settleUsageRecordCodeCustomerSegmentCalculation struct {
	client customersv1.CustomerSegmentCalculationServiceClient
}

func (s settleUsageRecordCodeCustomerSegmentCalculation) Deliver(ctx context.Context, rec settleUsageRecordCodeRecord) error {
	_, err := s.client.SimulateCustomerSegment(ctx, &customersv1.SimulateCustomerSegmentRequest{Details: &customersv1.SimulateCustomerSegmentRequest_Details{CurrencyCode: rec.Message}, CustomerSegment: &customersv1.CustomerSegment{CustomerSegmentId: rec.CurrencyCode}})
	return err
}

// settleUsageRecordCodeTourQuery writes records to acme.tours.v1.TourQueryService.
type settleUsageRecordCodeTourQuery struct {
	client toursv1.TourQueryServiceClient
}

func (s settleUsageRecordCodeTourQuery) Deliver(ctx context.Context, rec settleUsageRecordCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupTour, &toursv1.LookupTourRequest{TourId: rec.Kind})
	return err
}

// settleUsageRecordCodeSellerQuery writes records to acme.sellers.v1.SellerQueryService.
type settleUsageRecordCodeSellerQuery struct {
	client sellersv1.SellerQueryServiceClient
}

func (s settleUsageRecordCodeSellerQuery) Deliver(ctx context.Context, rec settleUsageRecordCodeRecord) error {
	_, err := s.client.SummarizeSellers(ctx, &sellersv1.SummarizeSellersRequest{Details: &sellersv1.SummarizeSellersRequest_Details{Format: rec.Kind, Cron: rec.Message}})
	return err
}
