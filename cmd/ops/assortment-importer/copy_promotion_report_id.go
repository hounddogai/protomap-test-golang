package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyPromotionReportID reads acme.promotions.v1.PromotionReportingService/GeneratePromotionReport and hands what it keeps to the sink of its kind.
func copyPromotionReportID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewPromotionReportingServiceClient(conn)
	got, err := origin.GeneratePromotionReport(ctx, &promotionsv1.GeneratePromotionReportRequest{Reason: "default-copy-promotion-report-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionReportingService/GeneratePromotionReport: %w", err)
	}
	rec := copyPromotionReportIDRecord{
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		ReportID:      got.GetReportId(),
		Status:        text.Normalize(got.GetResult().GetStatus()),
	}
	sinks := map[string]copyPromotionReportIDDestination{
		"household-calculation":        copyPromotionReportIDHouseholdCalculation{client: customersv1.NewHouseholdCalculationServiceClient(conn)},
		"software-license-calculation": copyPromotionReportIDSoftwareLicenseCalculation{client: licensingv1.NewSoftwareLicenseCalculationServiceClient(conn)},
	}
	return routeCopyPromotionReportID(ctx, "household-calculation", rec, sinks)
}

// copyPromotionReportIDDestination is where copyPromotionReportID hands each record.
type copyPromotionReportIDDestination interface {
	Push(ctx context.Context, rec copyPromotionReportIDRecord) error
}

// copyPromotionReportIDRecord is what copyPromotionReportID keeps of each GeneratePromotionReport response.
type copyPromotionReportIDRecord struct {
	CorrelationID string
	ReportID      string
	Status        string
}

// copyPromotionReportIDHouseholdCalculation hands records to acme.customers.v1.HouseholdCalculationService.
type copyPromotionReportIDHouseholdCalculation struct {
	client customersv1.HouseholdCalculationServiceClient
}

func (s copyPromotionReportIDHouseholdCalculation) Push(ctx context.Context, rec copyPromotionReportIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainHouseholdCalculation, &customersv1.ExplainHouseholdCalculationRequest{Household: &customersv1.Household{Name: rec.CorrelationID}})
	return err
}

// copyPromotionReportIDSoftwareLicenseCalculation sends records to acme.licensing.v1.SoftwareLicenseCalculationService.
type copyPromotionReportIDSoftwareLicenseCalculation struct {
	client licensingv1.SoftwareLicenseCalculationServiceClient
}

func (s copyPromotionReportIDSoftwareLicenseCalculation) Push(ctx context.Context, rec copyPromotionReportIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SimulateSoftwareLicense, &licensingv1.SimulateSoftwareLicenseRequest{SoftwareLicense: &licensingv1.SoftwareLicense{CurrencyCode: rec.Status}})
	return err
}

// routeCopyPromotionReportID hands a record to the sink registered for kind.
func routeCopyPromotionReportID(ctx context.Context, kind string, rec copyPromotionReportIDRecord, sinks map[string]copyPromotionReportIDDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Push(ctx, rec)
}
