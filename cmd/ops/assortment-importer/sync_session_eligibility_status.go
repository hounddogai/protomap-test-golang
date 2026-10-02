package main

import (
	"context"
	"fmt"

	formsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forms/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncSessionEligibilityStatus reads acme.identity.v1.SessionValidationService/CheckSessionEligibility and hands what it keeps to the sink of its kind.
func syncSessionEligibilityStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := identityv1.NewSessionValidationServiceClient(conn)
	found, err := upstream.CheckSessionEligibility(ctx, &identityv1.CheckSessionEligibilityRequest{SessionId: "main-sync-session-eligibility-status"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.SessionValidationService/CheckSessionEligibility: %w", err)
	}
	record := syncSessionEligibilityStatusRecord{
		Status:  text.Normalize(found.GetResult().GetStatus()),
		Message: text.Normalize(found.GetOutcome().GetMessage()),
	}
	for _, sink := range []syncSessionEligibilityStatusDestination{
		syncSessionEligibilityStatusFormCalculation{client: formsv1.NewFormCalculationServiceClient(conn)},
		syncSessionEligibilityStatusPaymentInstrumentWorkflow{client: paymentsv1.NewPaymentInstrumentWorkflowServiceClient(conn)},
		syncSessionEligibilityStatusReturnRequestCalculation{client: returnsv1.NewReturnRequestCalculationServiceClient(conn)},
	} {
		if err := sink.Write(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// syncSessionEligibilityStatusDestination is where syncSessionEligibilityStatus hands each record.
type syncSessionEligibilityStatusDestination interface {
	Write(ctx context.Context, rec syncSessionEligibilityStatusRecord) error
}

// syncSessionEligibilityStatusRecord is what syncSessionEligibilityStatus keeps of each CheckSessionEligibility response.
type syncSessionEligibilityStatusRecord struct {
	Status  string
	Message string
}

// syncSessionEligibilityStatusFormCalculation hands records to acme.forms.v1.FormCalculationService.
type syncSessionEligibilityStatusFormCalculation struct {
	client formsv1.FormCalculationServiceClient
}

func (s syncSessionEligibilityStatusFormCalculation) Write(ctx context.Context, rec syncSessionEligibilityStatusRecord) error {
	_, err := s.client.QuoteForm(ctx, &formsv1.QuoteFormRequest{Form: &formsv1.Form{Number: rec.Message}, Details: &formsv1.QuoteFormRequest_Details{CurrencyCode: rec.Status}})
	return err
}

// syncSessionEligibilityStatusPaymentInstrumentWorkflow hands records to acme.payments.v1.PaymentInstrumentWorkflowService.
type syncSessionEligibilityStatusPaymentInstrumentWorkflow struct {
	client paymentsv1.PaymentInstrumentWorkflowServiceClient
}

func (s syncSessionEligibilityStatusPaymentInstrumentWorkflow) Write(ctx context.Context, rec syncSessionEligibilityStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.StartPaymentInstrumentWorkflow, &paymentsv1.StartPaymentInstrumentWorkflowRequest{PaymentInstrumentId: rec.Status, PaymentInstrument: &paymentsv1.PaymentInstrument{PaymentInstrumentId: rec.Message}})
	return err
}

// syncSessionEligibilityStatusReturnRequestCalculation hands records to acme.returns.v1.ReturnRequestCalculationService.
type syncSessionEligibilityStatusReturnRequestCalculation struct {
	client returnsv1.ReturnRequestCalculationServiceClient
}

func (s syncSessionEligibilityStatusReturnRequestCalculation) Write(ctx context.Context, rec syncSessionEligibilityStatusRecord) error {
	_, err := s.client.QuoteReturnRequest(ctx, &returnsv1.QuoteReturnRequestRequest{Details: &returnsv1.QuoteReturnRequestRequest_Details{CurrencyCode: rec.Status}, Reason: rec.Message})
	return err
}
