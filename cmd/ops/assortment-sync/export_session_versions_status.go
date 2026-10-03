package main

import (
	"context"
	"fmt"

	expensesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/expenses/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	invoicingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/invoicing/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportSessionVersionsStatus reads acme.identity.v1.SessionHistoryService/PruneSessionVersions and hands what it keeps to the sink of its kind.
func exportSessionVersionsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := identityv1.NewSessionHistoryServiceClient(conn)
	resp, err := upstream.PruneSessionVersions(ctx, &identityv1.PruneSessionVersionsRequest{Reason: "primary-export-session-versions-status"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.SessionHistoryService/PruneSessionVersions: %w", err)
	}
	row := exportSessionVersionsStatusRecord{
		Status:        resp.GetResult().GetStatus(),
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return actOnExportSessionVersionsStatus(ctx, "fraud-rule-workflow", row, conn)
}

// exportSessionVersionsStatusSink is where exportSessionVersionsStatus hands each record.
type exportSessionVersionsStatusSink interface {
	Apply(ctx context.Context, rec exportSessionVersionsStatusRecord) error
}

// exportSessionVersionsStatusRecord is what exportSessionVersionsStatus keeps of each PruneSessionVersions response.
type exportSessionVersionsStatusRecord struct {
	Status        string
	Message       string
	CorrelationID string
}

// exportSessionVersionsStatusPriceQuoteApproval passes records to acme.pricing.v1.PriceQuoteApprovalService.
type exportSessionVersionsStatusPriceQuoteApproval struct {
	client pricingv1.PriceQuoteApprovalServiceClient
}

func (s exportSessionVersionsStatusPriceQuoteApproval) Apply(ctx context.Context, rec exportSessionVersionsStatusRecord) error {
	_, err := s.client.ListPendingPriceQuotes(ctx, &pricingv1.ListPendingPriceQuotesRequest{Filter: &pricingv1.ListPendingPriceQuotesRequest_Filter{Region: rec.Status, Query: rec.CorrelationID}})
	return err
}

// exportSessionVersionsStatusInvoiceBatchQuery writes records to acme.invoicing.v1.InvoiceBatchQueryService.
type exportSessionVersionsStatusInvoiceBatchQuery struct {
	client invoicingv1.InvoiceBatchQueryServiceClient
}

func (s exportSessionVersionsStatusInvoiceBatchQuery) Apply(ctx context.Context, rec exportSessionVersionsStatusRecord) error {
	_, err := s.client.LookupInvoiceBatch(ctx, &invoicingv1.LookupInvoiceBatchRequest{InvoiceBatchId: rec.Status})
	return err
}

// exportSessionVersionsStatusFraudRuleWorkflow passes records to acme.fraud.v1.FraudRuleWorkflowService.
type exportSessionVersionsStatusFraudRuleWorkflow struct {
	client fraudv1.FraudRuleWorkflowServiceClient
}

func (s exportSessionVersionsStatusFraudRuleWorkflow) Apply(ctx context.Context, rec exportSessionVersionsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.InspectFraudRuleWorkflow, &fraudv1.InspectFraudRuleWorkflowRequest{FraudRuleId: rec.Status})
	return err
}

// exportSessionVersionsStatusExpenseReportCalculation hands records to acme.expenses.v1.ExpenseReportCalculationService.
type exportSessionVersionsStatusExpenseReportCalculation struct {
	client expensesv1.ExpenseReportCalculationServiceClient
}

func (s exportSessionVersionsStatusExpenseReportCalculation) Apply(ctx context.Context, rec exportSessionVersionsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateExpenseReport, &expensesv1.CalculateExpenseReportRequest{Reason: rec.Message, ExpenseReport: &expensesv1.ExpenseReport{Number: rec.Status}})
	return err
}

// actOnExportSessionVersionsStatus runs the action registered for kind.
func actOnExportSessionVersionsStatus(ctx context.Context, kind string, rec exportSessionVersionsStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"price-quote-approval": func(ctx context.Context) error {
			return exportSessionVersionsStatusPriceQuoteApproval{client: pricingv1.NewPriceQuoteApprovalServiceClient(conn)}.Apply(ctx, rec)
		},
		"invoice-batch-query": func(ctx context.Context) error {
			return exportSessionVersionsStatusInvoiceBatchQuery{client: invoicingv1.NewInvoiceBatchQueryServiceClient(conn)}.Apply(ctx, rec)
		},
		"fraud-rule-workflow": func(ctx context.Context) error {
			return exportSessionVersionsStatusFraudRuleWorkflow{client: fraudv1.NewFraudRuleWorkflowServiceClient(conn)}.Apply(ctx, rec)
		},
		"expense-report-calculation": func(ctx context.Context) error {
			return exportSessionVersionsStatusExpenseReportCalculation{client: expensesv1.NewExpenseReportCalculationServiceClient(conn)}.Apply(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
