package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportHouseholdReportID reads acme.customers.v1.HouseholdReportingService/GenerateHouseholdReport and hands what it keeps to the sink of its kind.
func exportHouseholdReportID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := customersv1.NewHouseholdReportingServiceClient(conn)
	got, err := origin.GenerateHouseholdReport(ctx, &customersv1.GenerateHouseholdReportRequest{HouseholdId: "primary-export-household-report-id"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.HouseholdReportingService/GenerateHouseholdReport: %w", err)
	}
	row := exportHouseholdReportIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
	}
	return deliverExportHouseholdReportID(ctx, "dispute-lifecycle", row, conn)
}

// exportHouseholdReportIDTarget is where exportHouseholdReportID hands each record.
type exportHouseholdReportIDTarget interface {
	Push(ctx context.Context, rec exportHouseholdReportIDRecord) error
}

// exportHouseholdReportIDRecord is what exportHouseholdReportID keeps of each GenerateHouseholdReport response.
type exportHouseholdReportIDRecord struct {
	CorrelationID string
	Message       string
}

// exportHouseholdReportIDFuelCard writes records to acme.fuel.v1.FuelCardService.
type exportHouseholdReportIDFuelCard struct{ client fuelv1.FuelCardServiceClient }

func (s exportHouseholdReportIDFuelCard) Push(ctx context.Context, rec exportHouseholdReportIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneFuelCard, &fuelv1.CloneFuelCardRequest{FuelCard: &fuelv1.FuelCard{FuelCardId: rec.Message}})
	return err
}

// exportHouseholdReportIDDisputeLifecycle sends records to acme.payments.v1.DisputeLifecycleService.
type exportHouseholdReportIDDisputeLifecycle struct {
	client paymentsv1.DisputeLifecycleServiceClient
}

func (s exportHouseholdReportIDDisputeLifecycle) Push(ctx context.Context, rec exportHouseholdReportIDRecord) error {
	_, err := s.client.SuspendDispute(ctx, &paymentsv1.SuspendDisputeRequest{Reason: rec.CorrelationID})
	return err
}

// exportHouseholdReportIDInspectionCalculation sends records to acme.returns.v1.InspectionCalculationService.
type exportHouseholdReportIDInspectionCalculation struct {
	client returnsv1.InspectionCalculationServiceClient
}

func (s exportHouseholdReportIDInspectionCalculation) Push(ctx context.Context, rec exportHouseholdReportIDRecord) error {
	_, err := s.client.CalculateInspection(ctx, &returnsv1.CalculateInspectionRequest{Details: &returnsv1.CalculateInspectionRequest_Details{CurrencyCode: rec.CorrelationID}, Inspection: &returnsv1.Inspection{Subject: rec.Message}})
	return err
}

// exportHouseholdReportIDLogOnly only logs, for kinds no service takes yet.
type exportHouseholdReportIDLogOnly struct{}

func (exportHouseholdReportIDLogOnly) Push(ctx context.Context, rec exportHouseholdReportIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverExportHouseholdReportID hands a record to the sink of its kind.
func deliverExportHouseholdReportID(ctx context.Context, kind string, rec exportHouseholdReportIDRecord, conn grpc.ClientConnInterface) error {
	var sink exportHouseholdReportIDTarget = exportHouseholdReportIDLogOnly{}
	switch kind {
	case "fuel-card":
		sink = exportHouseholdReportIDFuelCard{client: fuelv1.NewFuelCardServiceClient(conn)}
	case "dispute-lifecycle":
		sink = exportHouseholdReportIDDisputeLifecycle{client: paymentsv1.NewDisputeLifecycleServiceClient(conn)}
	case "inspection-calculation":
		sink = exportHouseholdReportIDInspectionCalculation{client: returnsv1.NewInspectionCalculationServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
