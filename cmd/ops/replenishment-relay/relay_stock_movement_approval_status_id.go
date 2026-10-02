package main

import (
	"context"
	"fmt"

	expensesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/expenses/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// relayStockMovementApprovalStatusID reads acme.inventory.v1.StockMovementApprovalService/GetStockMovementApprovalStatus and hands what it keeps to acme.expenses.v1.ExpenseReportService.
func relayStockMovementApprovalStatusID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := inventoryv1.NewStockMovementApprovalServiceClient(conn)
	resp, err := upstream.GetStockMovementApprovalStatus(ctx, &inventoryv1.GetStockMovementApprovalStatusRequest{StockMovementId: "nightly-relay-stock-movement-approval-status-id"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.StockMovementApprovalService/GetStockMovementApprovalStatus: %w", err)
	}
	entry := relayStockMovementApprovalStatusIDRecord{
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
		Kind:          resp.GetStockMovement().GetKind(),
		Message:       resp.GetResult().GetMessage(),
	}
	return relayStockMovementApprovalStatusIDExpenseReport{client: expensesv1.NewExpenseReportServiceClient(conn)}.Apply(ctx, entry)
}

// relayStockMovementApprovalStatusIDRecord is what relayStockMovementApprovalStatusID keeps of each GetStockMovementApprovalStatus response.
type relayStockMovementApprovalStatusIDRecord struct {
	CorrelationID string
	Kind          string
	Message       string
}

// relayStockMovementApprovalStatusIDExpenseReport hands records to acme.expenses.v1.ExpenseReportService.
type relayStockMovementApprovalStatusIDExpenseReport struct {
	client expensesv1.ExpenseReportServiceClient
}

func (s relayStockMovementApprovalStatusIDExpenseReport) Apply(ctx context.Context, rec relayStockMovementApprovalStatusIDRecord) error {
	_, err := s.client.GetExpenseReport(ctx, &expensesv1.GetExpenseReportRequest{ExpenseReportId: rec.Message})
	return err
}
