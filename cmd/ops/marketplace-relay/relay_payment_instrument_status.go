package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayPaymentInstrumentStatus reads acme.payments.v1.PaymentInstrumentLifecycleService/TerminatePaymentInstrument and hands what it keeps to the sink of its kind.
func relayPaymentInstrumentStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := paymentsv1.NewPaymentInstrumentLifecycleServiceClient(conn)
	reply, err := upstream.TerminatePaymentInstrument(ctx, &paymentsv1.TerminatePaymentInstrumentRequest{Reason: "primary-relay-payment-instrument-status"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentInstrumentLifecycleService/TerminatePaymentInstrument: %w", err)
	}
	entry := relayPaymentInstrumentStatusRecord{
		Status:         reply.GetResult().GetStatus(),
		Message:        reply.GetResult().GetMessage(),
		CorrelationID:  text.Normalize(reply.GetResult().GetCorrelationId()),
		OutcomeMessage: reply.GetOutcome().GetMessage(),
	}
	return deliverRelayPaymentInstrumentStatus(ctx, "household-validation", entry, conn)
}

// relayPaymentInstrumentStatusSink is where relayPaymentInstrumentStatus hands each record.
type relayPaymentInstrumentStatusSink interface {
	Push(ctx context.Context, rec relayPaymentInstrumentStatusRecord) error
}

// relayPaymentInstrumentStatusRecord is what relayPaymentInstrumentStatus keeps of each TerminatePaymentInstrument response.
type relayPaymentInstrumentStatusRecord struct {
	Status         string
	Message        string
	CorrelationID  string
	OutcomeMessage string
}

// relayPaymentInstrumentStatusGiftCardBatchWorkflow sends records to acme.giftcards.v1.GiftCardBatchWorkflowService.
type relayPaymentInstrumentStatusGiftCardBatchWorkflow struct {
	client giftcardsv1.GiftCardBatchWorkflowServiceClient
}

func (s relayPaymentInstrumentStatusGiftCardBatchWorkflow) Push(ctx context.Context, rec relayPaymentInstrumentStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.InspectGiftCardBatchWorkflow, &giftcardsv1.InspectGiftCardBatchWorkflowRequest{GiftCardBatchId: rec.Message})
	return err
}

// relayPaymentInstrumentStatusGiftCardValidation hands records to acme.giftcards.v1.GiftCardValidationService.
type relayPaymentInstrumentStatusGiftCardValidation struct {
	client giftcardsv1.GiftCardValidationServiceClient
}

func (s relayPaymentInstrumentStatusGiftCardValidation) Push(ctx context.Context, rec relayPaymentInstrumentStatusRecord) error {
	_, err := s.client.ScoreGiftCard(ctx, &giftcardsv1.ScoreGiftCardRequest{Details: &giftcardsv1.ScoreGiftCardRequest_Details{CurrencyCode: rec.Status}, GiftCardId: rec.CorrelationID})
	return err
}

// relayPaymentInstrumentStatusHouseholdValidation sends records to acme.customers.v1.HouseholdValidationService.
type relayPaymentInstrumentStatusHouseholdValidation struct {
	client customersv1.HouseholdValidationServiceClient
}

func (s relayPaymentInstrumentStatusHouseholdValidation) Push(ctx context.Context, rec relayPaymentInstrumentStatusRecord) error {
	_, err := s.client.NormalizeHousehold(ctx, &customersv1.NormalizeHouseholdRequest{Household: &customersv1.Household{Name: rec.Message}, Details: &customersv1.NormalizeHouseholdRequest_Details{Locale: rec.CorrelationID}})
	return err
}

// relayPaymentInstrumentStatusLogOnly only logs, for kinds no service takes yet.
type relayPaymentInstrumentStatusLogOnly struct{}

func (relayPaymentInstrumentStatusLogOnly) Push(ctx context.Context, rec relayPaymentInstrumentStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverRelayPaymentInstrumentStatus hands a record to the sink of its kind.
func deliverRelayPaymentInstrumentStatus(ctx context.Context, kind string, rec relayPaymentInstrumentStatusRecord, conn grpc.ClientConnInterface) error {
	var sink relayPaymentInstrumentStatusSink = relayPaymentInstrumentStatusLogOnly{}
	switch kind {
	case "gift-card-batch-workflow":
		sink = relayPaymentInstrumentStatusGiftCardBatchWorkflow{client: giftcardsv1.NewGiftCardBatchWorkflowServiceClient(conn)}
	case "gift-card-validation":
		sink = relayPaymentInstrumentStatusGiftCardValidation{client: giftcardsv1.NewGiftCardValidationServiceClient(conn)}
	case "household-validation":
		sink = relayPaymentInstrumentStatusHouseholdValidation{client: customersv1.NewHouseholdValidationServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
