package main

import (
	"context"
	"fmt"

	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayWorkOrderRatesMessage reads acme.maintenance.v1.WorkOrderCalculationService/GetWorkOrderRates and hands what it keeps to the sink of its kind.
func relayWorkOrderRatesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := maintenancev1.NewWorkOrderCalculationServiceClient(conn)
	reply, err := reader.GetWorkOrderRates(ctx, &maintenancev1.GetWorkOrderRatesRequest{WorkOrderId: "main-relay-work-order-rates-message"})
	if err != nil {
		return fmt.Errorf("acme.maintenance.v1.WorkOrderCalculationService/GetWorkOrderRates: %w", err)
	}
	record := relayWorkOrderRatesMessageRecord{
		Message:     reply.GetResult().GetMessage(),
		Status:      reply.GetResult().GetStatus(),
		WorkOrderID: reply.GetWorkOrder().GetWorkOrderId(),
		Subject:     text.Normalize(reply.GetWorkOrder().GetSubject()),
	}
	return actOnRelayWorkOrderRatesMessage(ctx, "payment-instrument-sync", record, conn)
}

// relayWorkOrderRatesMessageWriter is where relayWorkOrderRatesMessage hands each record.
type relayWorkOrderRatesMessageWriter interface {
	Forward(ctx context.Context, rec relayWorkOrderRatesMessageRecord) error
}

// relayWorkOrderRatesMessageRecord is what relayWorkOrderRatesMessage keeps of each GetWorkOrderRates response.
type relayWorkOrderRatesMessageRecord struct {
	Message     string
	Status      string
	WorkOrderID string
	Subject     string
}

// relayWorkOrderRatesMessagePayoutApproval passes records to acme.payments.v1.PayoutApprovalService.
type relayWorkOrderRatesMessagePayoutApproval struct {
	client paymentsv1.PayoutApprovalServiceClient
}

func (s relayWorkOrderRatesMessagePayoutApproval) Forward(ctx context.Context, rec relayWorkOrderRatesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ApprovePayout, &paymentsv1.ApprovePayoutRequest{Details: &paymentsv1.ApprovePayoutRequest_Details{Comment: rec.Status}, Payout: &paymentsv1.Payout{Number: rec.WorkOrderID}})
	return err
}

// relayWorkOrderRatesMessageLoanApplicationCalculation writes records to acme.lending.v1.LoanApplicationCalculationService.
type relayWorkOrderRatesMessageLoanApplicationCalculation struct {
	client lendingv1.LoanApplicationCalculationServiceClient
}

func (s relayWorkOrderRatesMessageLoanApplicationCalculation) Forward(ctx context.Context, rec relayWorkOrderRatesMessageRecord) error {
	_, err := s.client.QuoteLoanApplication(ctx, &lendingv1.QuoteLoanApplicationRequest{LoanApplication: &lendingv1.LoanApplication{Notes: rec.WorkOrderID, LoanApplicationId: rec.Message}})
	return err
}

// relayWorkOrderRatesMessagePaymentInstrumentSync sends records to acme.payments.v1.PaymentInstrumentSyncService.
type relayWorkOrderRatesMessagePaymentInstrumentSync struct {
	client paymentsv1.PaymentInstrumentSyncServiceClient
}

func (s relayWorkOrderRatesMessagePaymentInstrumentSync) Forward(ctx context.Context, rec relayWorkOrderRatesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ResolvePaymentInstrumentConflict, &paymentsv1.ResolvePaymentInstrumentConflictRequest{PaymentInstrumentId: rec.WorkOrderID})
	return err
}

// actOnRelayWorkOrderRatesMessage runs the action registered for kind.
func actOnRelayWorkOrderRatesMessage(ctx context.Context, kind string, rec relayWorkOrderRatesMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"payout-approval": func(ctx context.Context) error {
			return relayWorkOrderRatesMessagePayoutApproval{client: paymentsv1.NewPayoutApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"loan-application-calculation": func(ctx context.Context) error {
			return relayWorkOrderRatesMessageLoanApplicationCalculation{client: lendingv1.NewLoanApplicationCalculationServiceClient(conn)}.Forward(ctx, rec)
		},
		"payment-instrument-sync": func(ctx context.Context) error {
			return relayWorkOrderRatesMessagePaymentInstrumentSync{client: paymentsv1.NewPaymentInstrumentSyncServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
