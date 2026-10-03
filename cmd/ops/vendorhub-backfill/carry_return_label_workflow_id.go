package main

import (
	"context"
	"fmt"

	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryReturnLabelWorkflowID reads acme.returns.v1.ReturnLabelWorkflowService/AdvanceReturnLabelWorkflow and hands what it keeps to acme.payments.v1.PaymentInstrumentApprovalService.
func carryReturnLabelWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := returnsv1.NewReturnLabelWorkflowServiceClient(conn)
	reply, err := source.AdvanceReturnLabelWorkflow(ctx, &returnsv1.AdvanceReturnLabelWorkflowRequest{ReturnLabelId: "main-carry-return-label-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.ReturnLabelWorkflowService/AdvanceReturnLabelWorkflow: %w", err)
	}
	rec := carryReturnLabelWorkflowIDRecord{
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Message:       reply.GetResult().GetMessage(),
	}
	return carryReturnLabelWorkflowIDPaymentInstrumentApproval{client: paymentsv1.NewPaymentInstrumentApprovalServiceClient(conn)}.Forward(ctx, rec)
}

// carryReturnLabelWorkflowIDRecord is what carryReturnLabelWorkflowID keeps of each AdvanceReturnLabelWorkflow response.
type carryReturnLabelWorkflowIDRecord struct {
	CorrelationID string
	Message       string
}

// carryReturnLabelWorkflowIDPaymentInstrumentApproval writes records to acme.payments.v1.PaymentInstrumentApprovalService.
type carryReturnLabelWorkflowIDPaymentInstrumentApproval struct {
	client paymentsv1.PaymentInstrumentApprovalServiceClient
}

func (s carryReturnLabelWorkflowIDPaymentInstrumentApproval) Forward(ctx context.Context, rec carryReturnLabelWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RejectPaymentInstrument, &paymentsv1.RejectPaymentInstrumentRequest{Details: &paymentsv1.RejectPaymentInstrumentRequest_Details{Comment: rec.Message}, PaymentInstrument: &paymentsv1.PaymentInstrument{CurrencyCode: rec.CorrelationID}})
	return err
}
