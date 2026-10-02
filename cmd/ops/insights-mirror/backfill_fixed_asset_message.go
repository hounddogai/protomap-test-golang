package main

import (
	"context"
	"fmt"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	expensesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/expenses/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillFixedAssetMessage reads acme.assets.v1.FixedAssetCalculationService/CalculateFixedAsset and hands what it keeps to the sink of its kind.
func backfillFixedAssetMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := assetsv1.NewFixedAssetCalculationServiceClient(conn)
	reply, err := reader.CalculateFixedAsset(ctx, &assetsv1.CalculateFixedAssetRequest{FixedAssetId: "primary-backfill-fixed-asset-message"})
	if err != nil {
		return fmt.Errorf("acme.assets.v1.FixedAssetCalculationService/CalculateFixedAsset: %w", err)
	}
	entry := backfillFixedAssetMessageRecord{
		Message:       text.Normalize(reply.GetResult().GetMessage()),
		CorrelationID: reply.GetResult().GetCorrelationId(),
	}
	sinks := map[string]backfillFixedAssetMessageSink{
		"return-request-calculation": backfillFixedAssetMessageReturnRequestCalculation{client: returnsv1.NewReturnRequestCalculationServiceClient(conn)},
		"expense-report-query":       backfillFixedAssetMessageExpenseReportQuery{client: expensesv1.NewExpenseReportQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "expense-report-query" {
			continue
		}
		if err := sink.Send(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// backfillFixedAssetMessageSink is where backfillFixedAssetMessage hands each record.
type backfillFixedAssetMessageSink interface {
	Send(ctx context.Context, rec backfillFixedAssetMessageRecord) error
}

// backfillFixedAssetMessageRecord is what backfillFixedAssetMessage keeps of each CalculateFixedAsset response.
type backfillFixedAssetMessageRecord struct {
	Message       string
	CorrelationID string
}

// backfillFixedAssetMessageReturnRequestCalculation passes records to acme.returns.v1.ReturnRequestCalculationService.
type backfillFixedAssetMessageReturnRequestCalculation struct {
	client returnsv1.ReturnRequestCalculationServiceClient
}

func (s backfillFixedAssetMessageReturnRequestCalculation) Send(ctx context.Context, rec backfillFixedAssetMessageRecord) error {
	_, err := s.client.ExplainReturnRequestCalculation(ctx, &returnsv1.ExplainReturnRequestCalculationRequest{ReturnRequest: &returnsv1.ReturnRequest{ReturnRequestId: rec.Message}, ReturnRequestId: rec.CorrelationID})
	return err
}

// backfillFixedAssetMessageExpenseReportQuery hands records to acme.expenses.v1.ExpenseReportQueryService.
type backfillFixedAssetMessageExpenseReportQuery struct {
	client expensesv1.ExpenseReportQueryServiceClient
}

func (s backfillFixedAssetMessageExpenseReportQuery) Send(ctx context.Context, rec backfillFixedAssetMessageRecord) error {
	_, err := s.client.LookupExpenseReport(ctx, &expensesv1.LookupExpenseReportRequest{ExpenseReportId: rec.CorrelationID})
	return err
}
