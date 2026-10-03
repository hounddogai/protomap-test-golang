package main

import (
	"context"
	"fmt"

	budgetingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/budgeting/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	payrollv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payroll/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayPendingConsentRecordsToken reads acme.customers.v1.ConsentRecordApprovalService/ListPendingConsentRecords and hands what it keeps to the sink of its kind.
func replayPendingConsentRecordsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := customersv1.NewConsentRecordApprovalServiceClient(conn)
	resp, err := origin.ListPendingConsentRecords(ctx, &customersv1.ListPendingConsentRecordsRequest{OrderBy: "primary-replay-pending-consent-records-token"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.ConsentRecordApprovalService/ListPendingConsentRecords: %w", err)
	}
	row := replayPendingConsentRecordsTokenRecord{
		NextPageToken: text.Normalize(resp.GetPageInfo().GetNextPageToken()),
		Message:       resp.GetResult().GetMessage(),
		Status:        resp.GetResult().GetStatus(),
	}
	sinks := map[string]replayPendingConsentRecordsTokenWriter{
		"budget-calculation": replayPendingConsentRecordsTokenBudgetCalculation{client: budgetingv1.NewBudgetCalculationServiceClient(conn)},
		"pay-run":            replayPendingConsentRecordsTokenPayRun{client: payrollv1.NewPayRunServiceClient(conn)},
		"seller":             replayPendingConsentRecordsTokenSeller{client: sellersv1.NewSellerServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "pay-run" {
			continue
		}
		if err := sink.Apply(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// replayPendingConsentRecordsTokenWriter is where replayPendingConsentRecordsToken hands each record.
type replayPendingConsentRecordsTokenWriter interface {
	Apply(ctx context.Context, rec replayPendingConsentRecordsTokenRecord) error
}

// replayPendingConsentRecordsTokenRecord is what replayPendingConsentRecordsToken keeps of each ListPendingConsentRecords response.
type replayPendingConsentRecordsTokenRecord struct {
	NextPageToken string
	Message       string
	Status        string
}

// replayPendingConsentRecordsTokenBudgetCalculation sends records to acme.budgeting.v1.BudgetCalculationService.
type replayPendingConsentRecordsTokenBudgetCalculation struct {
	client budgetingv1.BudgetCalculationServiceClient
}

func (s replayPendingConsentRecordsTokenBudgetCalculation) Apply(ctx context.Context, rec replayPendingConsentRecordsTokenRecord) error {
	_, err := s.client.CompareBudgetOptions(ctx, &budgetingv1.CompareBudgetOptionsRequest{Budget: &budgetingv1.Budget{BudgetId: rec.Message, CurrencyCode: rec.Status}, Details: &budgetingv1.CompareBudgetOptionsRequest_Details{CurrencyCode: rec.NextPageToken}})
	return err
}

// replayPendingConsentRecordsTokenPayRun writes records to acme.payroll.v1.PayRunService.
type replayPendingConsentRecordsTokenPayRun struct{ client payrollv1.PayRunServiceClient }

func (s replayPendingConsentRecordsTokenPayRun) Apply(ctx context.Context, rec replayPendingConsentRecordsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreatePayRun, &payrollv1.CreatePayRunRequest{PayRun: &payrollv1.PayRun{PayRunId: rec.NextPageToken}})
	return err
}

// replayPendingConsentRecordsTokenSeller sends records to acme.sellers.v1.SellerService.
type replayPendingConsentRecordsTokenSeller struct{ client sellersv1.SellerServiceClient }

func (s replayPendingConsentRecordsTokenSeller) Apply(ctx context.Context, rec replayPendingConsentRecordsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.DeleteSeller, &sellersv1.DeleteSellerRequest{SellerId: rec.NextPageToken, Reason: rec.Status, Etag: rec.Message})
	return err
}
