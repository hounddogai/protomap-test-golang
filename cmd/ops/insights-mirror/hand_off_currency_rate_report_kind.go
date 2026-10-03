package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffCurrencyRateReportKind reads acme.pricing.v1.CurrencyRateReportingService/FetchCurrencyRateReport and hands what it keeps to the sink of its kind.
func handOffCurrencyRateReportKind(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := pricingv1.NewCurrencyRateReportingServiceClient(conn)
	found, err := origin.FetchCurrencyRateReport(ctx, &pricingv1.FetchCurrencyRateReportRequest{CurrencyRateId: "live-hand-off-currency-rate-report-kind"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.CurrencyRateReportingService/FetchCurrencyRateReport: %w", err)
	}
	record := handOffCurrencyRateReportKindRecord{
		Kind:          text.Normalize(found.GetCurrencyRate().GetKind()),
		Source:        found.GetCurrencyRate().GetSource(),
		CorrelationID: found.GetCurrencyRate().GetCorrelationId(),
	}
	return deliverHandOffCurrencyRateReportKind(ctx, "customer-calculation", record, conn)
}

// handOffCurrencyRateReportKindTarget is where handOffCurrencyRateReportKind hands each record.
type handOffCurrencyRateReportKindTarget interface {
	Deliver(ctx context.Context, rec handOffCurrencyRateReportKindRecord) error
}

// handOffCurrencyRateReportKindRecord is what handOffCurrencyRateReportKind keeps of each FetchCurrencyRateReport response.
type handOffCurrencyRateReportKindRecord struct {
	Kind          string
	Source        string
	CorrelationID string
}

// handOffCurrencyRateReportKindPutawayTaskApproval passes records to acme.warehousing.v1.PutawayTaskApprovalService.
type handOffCurrencyRateReportKindPutawayTaskApproval struct {
	client warehousingv1.PutawayTaskApprovalServiceClient
}

func (s handOffCurrencyRateReportKindPutawayTaskApproval) Deliver(ctx context.Context, rec handOffCurrencyRateReportKindRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubmitPutawayTask, &warehousingv1.SubmitPutawayTaskRequest{Reason: rec.Source, Details: &warehousingv1.SubmitPutawayTaskRequest_Details{ApproverEmail: rec.CorrelationID}, PutawayTask: &warehousingv1.PutawayTask{PutawayTaskId: rec.Kind}})
	return err
}

// handOffCurrencyRateReportKindCustomerCalculation sends records to acme.customers.v1.CustomerCalculationService.
type handOffCurrencyRateReportKindCustomerCalculation struct {
	client customersv1.CustomerCalculationServiceClient
}

func (s handOffCurrencyRateReportKindCustomerCalculation) Deliver(ctx context.Context, rec handOffCurrencyRateReportKindRecord) error {
	_, err := s.client.CalculateCustomer(ctx, &customersv1.CalculateCustomerRequest{Customer: &customersv1.Customer{CustomerId: rec.CorrelationID}, CustomerId: rec.Kind, Details: &customersv1.CalculateCustomerRequest_Details{CurrencyCode: rec.Source}})
	return err
}

// handOffCurrencyRateReportKindLogOnly only logs, for kinds no service takes yet.
type handOffCurrencyRateReportKindLogOnly struct{}

func (handOffCurrencyRateReportKindLogOnly) Deliver(ctx context.Context, rec handOffCurrencyRateReportKindRecord) error {
	slog.InfoContext(ctx, "no sink for record", "kind", rec.Kind)
	return nil
}

// deliverHandOffCurrencyRateReportKind hands a record to the sink of its kind.
func deliverHandOffCurrencyRateReportKind(ctx context.Context, kind string, rec handOffCurrencyRateReportKindRecord, conn grpc.ClientConnInterface) error {
	var sink handOffCurrencyRateReportKindTarget = handOffCurrencyRateReportKindLogOnly{}
	switch kind {
	case "putaway-task-approval":
		sink = handOffCurrencyRateReportKindPutawayTaskApproval{client: warehousingv1.NewPutawayTaskApprovalServiceClient(conn)}
	case "customer-calculation":
		sink = handOffCurrencyRateReportKindCustomerCalculation{client: customersv1.NewCustomerCalculationServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
