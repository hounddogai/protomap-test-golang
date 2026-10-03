package main

import (
	"context"
	"fmt"

	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"google.golang.org/grpc"
)

// settlePaymentWorkflowMessage reads acme.payments.v1.PaymentWorkflowService/CancelPaymentWorkflow and hands what it keeps to acme.payments.v1.PaymentInstrumentSyncService.
func settlePaymentWorkflowMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := paymentsv1.NewPaymentWorkflowServiceClient(conn)
	found, err := origin.CancelPaymentWorkflow(ctx, &paymentsv1.CancelPaymentWorkflowRequest{Reason: "default-settle-payment-workflow-message"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentWorkflowService/CancelPaymentWorkflow: %w", err)
	}
	entry := settlePaymentWorkflowMessageRecord{
		Message:       found.GetResult().GetMessage(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Notes:         found.GetPayment().GetNotes(),
	}
	return settlePaymentWorkflowMessagePaymentInstrumentSync{client: paymentsv1.NewPaymentInstrumentSyncServiceClient(conn)}.Write(ctx, entry)
}

// settlePaymentWorkflowMessageRecord is what settlePaymentWorkflowMessage keeps of each CancelPaymentWorkflow response.
type settlePaymentWorkflowMessageRecord struct {
	Message       string
	CorrelationID string
	Notes         string
}

// settlePaymentWorkflowMessagePaymentInstrumentSync writes records to acme.payments.v1.PaymentInstrumentSyncService.
type settlePaymentWorkflowMessagePaymentInstrumentSync struct {
	client paymentsv1.PaymentInstrumentSyncServiceClient
}

func (s settlePaymentWorkflowMessagePaymentInstrumentSync) Write(ctx context.Context, rec settlePaymentWorkflowMessageRecord) error {
	_, err := s.client.PushPaymentInstrument(ctx, &paymentsv1.PushPaymentInstrumentRequest{Details: &paymentsv1.PushPaymentInstrumentRequest_Details{Resolution: rec.Message}, PaymentInstrumentId: rec.CorrelationID})
	return err
}
