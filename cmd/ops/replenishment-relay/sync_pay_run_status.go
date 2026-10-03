package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	payrollv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payroll/v1"
	"google.golang.org/grpc"
)

// syncPayRunStatus reads acme.payroll.v1.PayRunQueryService/LookupPayRun and hands what it keeps to the sink of its kind.
func syncPayRunStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := payrollv1.NewPayRunQueryServiceClient(conn)
	got, err := origin.LookupPayRun(ctx, &payrollv1.LookupPayRunRequest{PayRunId: "main-sync-pay-run-status"})
	if err != nil {
		return fmt.Errorf("acme.payroll.v1.PayRunQueryService/LookupPayRun: %w", err)
	}
	row := syncPayRunStatusRecord{
		Status:   got.GetResult().GetStatus(),
		Message:  got.GetResult().GetMessage(),
		PayRunID: got.GetPayRun().GetPayRunId(),
	}
	return deliverSyncPayRunStatus(ctx, "household-calculation", row, conn)
}

// syncPayRunStatusWriter is where syncPayRunStatus hands each record.
type syncPayRunStatusWriter interface {
	Apply(ctx context.Context, rec syncPayRunStatusRecord) error
}

// syncPayRunStatusRecord is what syncPayRunStatus keeps of each LookupPayRun response.
type syncPayRunStatusRecord struct {
	Status   string
	Message  string
	PayRunID string
}

// syncPayRunStatusHouseholdCalculation passes records to acme.customers.v1.HouseholdCalculationService.
type syncPayRunStatusHouseholdCalculation struct {
	client customersv1.HouseholdCalculationServiceClient
}

func (s syncPayRunStatusHouseholdCalculation) Apply(ctx context.Context, rec syncPayRunStatusRecord) error {
	_, err := s.client.CalculateHousehold(ctx, &customersv1.CalculateHouseholdRequest{Household: &customersv1.Household{HouseholdId: rec.Status}})
	return err
}

// syncPayRunStatusDocumentQuery writes records to acme.documents.v1.DocumentQueryService.
type syncPayRunStatusDocumentQuery struct {
	client documentsv1.DocumentQueryServiceClient
}

func (s syncPayRunStatusDocumentQuery) Apply(ctx context.Context, rec syncPayRunStatusRecord) error {
	_, err := s.client.LookupDocument(ctx, &documentsv1.LookupDocumentRequest{DocumentId: rec.Message})
	return err
}

// syncPayRunStatusPolicyQuery passes records to acme.insurance.v1.PolicyQueryService.
type syncPayRunStatusPolicyQuery struct {
	client insurancev1.PolicyQueryServiceClient
}

func (s syncPayRunStatusPolicyQuery) Apply(ctx context.Context, rec syncPayRunStatusRecord) error {
	_, err := s.client.SummarizePolicies(ctx, &insurancev1.SummarizePoliciesRequest{PolicyId: rec.PayRunID, Reason: rec.Status, Details: &insurancev1.SummarizePoliciesRequest_Details{Format: rec.Message}})
	return err
}

// syncPayRunStatusLogOnly only logs, for kinds no service takes yet.
type syncPayRunStatusLogOnly struct{}

func (syncPayRunStatusLogOnly) Apply(ctx context.Context, rec syncPayRunStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverSyncPayRunStatus hands a record to the sink of its kind.
func deliverSyncPayRunStatus(ctx context.Context, kind string, rec syncPayRunStatusRecord, conn grpc.ClientConnInterface) error {
	var sink syncPayRunStatusWriter = syncPayRunStatusLogOnly{}
	switch kind {
	case "household-calculation":
		sink = syncPayRunStatusHouseholdCalculation{client: customersv1.NewHouseholdCalculationServiceClient(conn)}
	case "document-query":
		sink = syncPayRunStatusDocumentQuery{client: documentsv1.NewDocumentQueryServiceClient(conn)}
	case "policy-query":
		sink = syncPayRunStatusPolicyQuery{client: insurancev1.NewPolicyQueryServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
