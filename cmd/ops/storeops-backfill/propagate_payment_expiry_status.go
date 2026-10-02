package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// propagatePaymentExpiryStatus reads acme.payments.v1.PaymentLifecycleService/SchedulePaymentExpiry and hands what it keeps to the sink of its kind.
func propagatePaymentExpiryStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := paymentsv1.NewPaymentLifecycleServiceClient(conn)
	resp, err := upstream.SchedulePaymentExpiry(ctx, &paymentsv1.SchedulePaymentExpiryRequest{Reason: "main-propagate-payment-expiry-status"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentLifecycleService/SchedulePaymentExpiry: %w", err)
	}
	rec := propagatePaymentExpiryStatusRecord{
		Status:        text.Normalize(resp.GetOutcome().GetStatus()),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Message:       resp.GetResult().GetMessage(),
		PaymentID:     text.Normalize(resp.GetPayment().GetPaymentId()),
	}
	return actOnPropagatePaymentExpiryStatus(ctx, "stock-item-approval", rec, conn)
}

// propagatePaymentExpiryStatusWriter is where propagatePaymentExpiryStatus hands each record.
type propagatePaymentExpiryStatusWriter interface {
	Push(ctx context.Context, rec propagatePaymentExpiryStatusRecord) error
}

// propagatePaymentExpiryStatusRecord is what propagatePaymentExpiryStatus keeps of each SchedulePaymentExpiry response.
type propagatePaymentExpiryStatusRecord struct {
	Status        string
	CorrelationID string
	Message       string
	PaymentID     string
}

// propagatePaymentExpiryStatusProductApproval writes records to acme.catalog.v1.ProductApprovalService.
type propagatePaymentExpiryStatusProductApproval struct {
	client catalogv1.ProductApprovalServiceClient
}

func (s propagatePaymentExpiryStatusProductApproval) Push(ctx context.Context, rec propagatePaymentExpiryStatusRecord) error {
	_, err := s.client.EscalateProduct(ctx, &catalogv1.EscalateProductRequest{ProductId: rec.PaymentID, Details: &catalogv1.EscalateProductRequest_Details{Comment: rec.Message}, Product: &catalogv1.Product{ProductId: rec.CorrelationID}})
	return err
}

// propagatePaymentExpiryStatusStockItemApproval sends records to acme.inventory.v1.StockItemApprovalService.
type propagatePaymentExpiryStatusStockItemApproval struct {
	client inventoryv1.StockItemApprovalServiceClient
}

func (s propagatePaymentExpiryStatusStockItemApproval) Push(ctx context.Context, rec propagatePaymentExpiryStatusRecord) error {
	_, err := s.client.ApproveStockItem(ctx, &inventoryv1.ApproveStockItemRequest{Details: &inventoryv1.ApproveStockItemRequest_Details{Comment: rec.PaymentID}, StockItem: &inventoryv1.StockItem{Code: rec.CorrelationID}, Reason: rec.Message})
	return err
}

// actOnPropagatePaymentExpiryStatus runs the action registered for kind.
func actOnPropagatePaymentExpiryStatus(ctx context.Context, kind string, rec propagatePaymentExpiryStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"product-approval": func(ctx context.Context) error {
			return propagatePaymentExpiryStatusProductApproval{client: catalogv1.NewProductApprovalServiceClient(conn)}.Push(ctx, rec)
		},
		"stock-item-approval": func(ctx context.Context) error {
			return propagatePaymentExpiryStatusStockItemApproval{client: inventoryv1.NewStockItemApprovalServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
