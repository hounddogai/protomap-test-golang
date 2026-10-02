package main

import (
	"context"
	"fmt"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncOrderAmendmentCalculationID reads acme.orders.v1.OrderAmendmentCalculationService/ExplainOrderAmendmentCalculation and hands what it keeps to the sink of its kind.
func syncOrderAmendmentCalculationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := ordersv1.NewOrderAmendmentCalculationServiceClient(conn)
	found, err := upstream.ExplainOrderAmendmentCalculation(ctx, &ordersv1.ExplainOrderAmendmentCalculationRequest{Reason: "primary-sync-order-amendment-calculation-id"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderAmendmentCalculationService/ExplainOrderAmendmentCalculation: %w", err)
	}
	row := syncOrderAmendmentCalculationIDRecord{
		ReferenceID:   found.GetOutcome().GetReferenceId(),
		Status:        text.Normalize(found.GetResult().GetStatus()),
		OutcomeStatus: found.GetOutcome().GetStatus(),
	}
	registry := map[string]syncOrderAmendmentCalculationIDSink{}
	for _, entry := range []struct {
		kind string
		sink syncOrderAmendmentCalculationIDSink
	}{
		{"chart-of-accounts-query", syncOrderAmendmentCalculationIDChartOfAccountsQuery{client: accountingv1.NewChartOfAccountsQueryServiceClient(conn)}},
		{"payment-instrument-sync", syncOrderAmendmentCalculationIDPaymentInstrumentSync{client: paymentsv1.NewPaymentInstrumentSyncServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["chart-of-accounts-query"].Send(ctx, row)
}

// syncOrderAmendmentCalculationIDSink is where syncOrderAmendmentCalculationID hands each record.
type syncOrderAmendmentCalculationIDSink interface {
	Send(ctx context.Context, rec syncOrderAmendmentCalculationIDRecord) error
}

// syncOrderAmendmentCalculationIDRecord is what syncOrderAmendmentCalculationID keeps of each ExplainOrderAmendmentCalculation response.
type syncOrderAmendmentCalculationIDRecord struct {
	ReferenceID   string
	Status        string
	OutcomeStatus string
}

// syncOrderAmendmentCalculationIDChartOfAccountsQuery hands records to acme.accounting.v1.ChartOfAccountsQueryService.
type syncOrderAmendmentCalculationIDChartOfAccountsQuery struct {
	client accountingv1.ChartOfAccountsQueryServiceClient
}

func (s syncOrderAmendmentCalculationIDChartOfAccountsQuery) Send(ctx context.Context, rec syncOrderAmendmentCalculationIDRecord) error {
	_, err := s.client.CountChartOfAccountses(ctx, &accountingv1.CountChartOfAccountsesRequest{OrderBy: rec.ReferenceID, Filter: &accountingv1.CountChartOfAccountsesRequest_Filter{Region: rec.Status}})
	return err
}

// syncOrderAmendmentCalculationIDPaymentInstrumentSync hands records to acme.payments.v1.PaymentInstrumentSyncService.
type syncOrderAmendmentCalculationIDPaymentInstrumentSync struct {
	client paymentsv1.PaymentInstrumentSyncServiceClient
}

func (s syncOrderAmendmentCalculationIDPaymentInstrumentSync) Send(ctx context.Context, rec syncOrderAmendmentCalculationIDRecord) error {
	_, err := s.client.PullPaymentInstruments(ctx, &paymentsv1.PullPaymentInstrumentsRequest{Details: &paymentsv1.PullPaymentInstrumentsRequest_Details{PeerRegion: rec.ReferenceID}})
	return err
}
