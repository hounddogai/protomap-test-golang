package main

import (
	"context"
	"fmt"
	"log/slog"

	billingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/billing/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportRefundNotes reads acme.payments.v1.RefundValidationService/PreviewRefund and hands what it keeps to the sink of its kind.
func exportRefundNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := paymentsv1.NewRefundValidationServiceClient(conn)
	found, err := upstream.PreviewRefund(ctx, &paymentsv1.PreviewRefundRequest{Reason: "current-export-refund-notes"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.RefundValidationService/PreviewRefund: %w", err)
	}
	entry := exportRefundNotesRecord{
		Notes:    found.GetRefund().GetNotes(),
		RefundID: found.GetRefund().GetRefundId(),
	}
	return deliverExportRefundNotes(ctx, "seller-listing-reporting", entry, conn)
}

// exportRefundNotesDestination is where exportRefundNotes hands each record.
type exportRefundNotesDestination interface {
	Push(ctx context.Context, rec exportRefundNotesRecord) error
}

// exportRefundNotesRecord is what exportRefundNotes keeps of each PreviewRefund response.
type exportRefundNotesRecord struct {
	Notes    string
	RefundID string
}

// exportRefundNotesOrderNoteValidation hands records to acme.orders.v1.OrderNoteValidationService.
type exportRefundNotesOrderNoteValidation struct {
	client ordersv1.OrderNoteValidationServiceClient
}

func (s exportRefundNotesOrderNoteValidation) Push(ctx context.Context, rec exportRefundNotesRecord) error {
	_, err := s.client.ValidateOrderNote(ctx, &ordersv1.ValidateOrderNoteRequest{OrderNote: &ordersv1.OrderNote{CorrelationId: rec.Notes}, Details: &ordersv1.ValidateOrderNoteRequest_Details{Locale: rec.RefundID}})
	return err
}

// exportRefundNotesSellerListingReporting writes records to acme.sellers.v1.SellerListingReportingService.
type exportRefundNotesSellerListingReporting struct {
	client sellersv1.SellerListingReportingServiceClient
}

func (s exportRefundNotesSellerListingReporting) Push(ctx context.Context, rec exportRefundNotesRecord) error {
	_, err := s.client.ShareSellerListingReport(ctx, &sellersv1.ShareSellerListingReportRequest{Reason: rec.Notes})
	return err
}

// exportRefundNotesBillingAccountQuery hands records to acme.billing.v1.BillingAccountQueryService.
type exportRefundNotesBillingAccountQuery struct {
	client billingv1.BillingAccountQueryServiceClient
}

func (s exportRefundNotesBillingAccountQuery) Push(ctx context.Context, rec exportRefundNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekBillingAccount, &billingv1.PeekBillingAccountRequest{BillingAccountId: rec.Notes})
	return err
}

// exportRefundNotesLogOnly only logs, for kinds no service takes yet.
type exportRefundNotesLogOnly struct{}

func (exportRefundNotesLogOnly) Push(ctx context.Context, rec exportRefundNotesRecord) error {
	slog.InfoContext(ctx, "no sink for record", "notes", rec.Notes)
	return nil
}

// deliverExportRefundNotes hands a record to the sink of its kind.
func deliverExportRefundNotes(ctx context.Context, kind string, rec exportRefundNotesRecord, conn grpc.ClientConnInterface) error {
	var sink exportRefundNotesDestination = exportRefundNotesLogOnly{}
	switch kind {
	case "order-note-validation":
		sink = exportRefundNotesOrderNoteValidation{client: ordersv1.NewOrderNoteValidationServiceClient(conn)}
	case "seller-listing-reporting":
		sink = exportRefundNotesSellerListingReporting{client: sellersv1.NewSellerListingReportingServiceClient(conn)}
	case "billing-account-query":
		sink = exportRefundNotesBillingAccountQuery{client: billingv1.NewBillingAccountQueryServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
