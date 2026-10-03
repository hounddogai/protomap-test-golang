package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryPaymentNotes reads acme.payments.v1.PaymentValidationService/ValidatePayment and hands what it keeps to the sink of its kind.
func carryPaymentNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := paymentsv1.NewPaymentValidationServiceClient(conn)
	resp, err := source.ValidatePayment(ctx, &paymentsv1.ValidatePaymentRequest{Reason: "nightly-carry-payment-notes"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentValidationService/ValidatePayment: %w", err)
	}
	rec := carryPaymentNotesRecord{
		Notes:   resp.GetPayment().GetNotes(),
		Message: resp.GetOutcome().GetMessage(),
		Status:  text.Normalize(resp.GetOutcome().GetStatus()),
	}
	sinks := map[string]carryPaymentNotesDestination{
		"packing-slip-workflow":  carryPaymentNotesPackingSlipWorkflow{client: fulfillmentv1.NewPackingSlipWorkflowServiceClient(conn)},
		"saved-list-calculation": carryPaymentNotesSavedListCalculation{client: cartv1.NewSavedListCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "packing-slip-workflow" {
			continue
		}
		if err := sink.Write(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// carryPaymentNotesDestination is where carryPaymentNotes hands each record.
type carryPaymentNotesDestination interface {
	Write(ctx context.Context, rec carryPaymentNotesRecord) error
}

// carryPaymentNotesRecord is what carryPaymentNotes keeps of each ValidatePayment response.
type carryPaymentNotesRecord struct {
	Notes   string
	Message string
	Status  string
}

// carryPaymentNotesPackingSlipWorkflow hands records to acme.fulfillment.v1.PackingSlipWorkflowService.
type carryPaymentNotesPackingSlipWorkflow struct {
	client fulfillmentv1.PackingSlipWorkflowServiceClient
}

func (s carryPaymentNotesPackingSlipWorkflow) Write(ctx context.Context, rec carryPaymentNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.InspectPackingSlipWorkflow, &fulfillmentv1.InspectPackingSlipWorkflowRequest{PackingSlipId: rec.Notes})
	return err
}

// carryPaymentNotesSavedListCalculation hands records to acme.cart.v1.SavedListCalculationService.
type carryPaymentNotesSavedListCalculation struct {
	client cartv1.SavedListCalculationServiceClient
}

func (s carryPaymentNotesSavedListCalculation) Write(ctx context.Context, rec carryPaymentNotesRecord) error {
	_, err := s.client.ExplainSavedListCalculation(ctx, &cartv1.ExplainSavedListCalculationRequest{Reason: rec.Status, SavedList: &cartv1.SavedList{SavedListId: rec.Notes}})
	return err
}
