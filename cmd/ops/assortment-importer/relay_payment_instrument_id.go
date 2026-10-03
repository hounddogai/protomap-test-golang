package main

import (
	"context"
	"fmt"

	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	webbffv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webbff/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayPaymentInstrumentID reads acme.payments.v1.PaymentInstrumentLifecycleService/ActivatePaymentInstrument and hands what it keeps to the sink of its kind.
func relayPaymentInstrumentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := paymentsv1.NewPaymentInstrumentLifecycleServiceClient(conn)
	reply, err := reader.ActivatePaymentInstrument(ctx, &paymentsv1.ActivatePaymentInstrumentRequest{Reason: "current-relay-payment-instrument-id"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentInstrumentLifecycleService/ActivatePaymentInstrument: %w", err)
	}
	rec := relayPaymentInstrumentIDRecord{
		ReferenceID:   reply.GetOutcome().GetReferenceId(),
		Status:        text.Normalize(reply.GetOutcome().GetStatus()),
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Message:       reply.GetOutcome().GetMessage(),
	}
	sinks := map[string]relayPaymentInstrumentIDDestination{
		"ledger-account-query": relayPaymentInstrumentIDLedgerAccountQuery{client: ledgerv1.NewLedgerAccountQueryServiceClient(conn)},
		"page-composition":     relayPaymentInstrumentIDPageComposition{client: webbffv1.NewPageCompositionServiceClient(conn)},
		"job-opening-query":    relayPaymentInstrumentIDJobOpeningQuery{client: recruitingv1.NewJobOpeningQueryServiceClient(conn)},
		"order-note-approval":  relayPaymentInstrumentIDOrderNoteApproval{client: ordersv1.NewOrderNoteApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "page-composition" {
			continue
		}
		if err := sink.Push(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// relayPaymentInstrumentIDDestination is where relayPaymentInstrumentID hands each record.
type relayPaymentInstrumentIDDestination interface {
	Push(ctx context.Context, rec relayPaymentInstrumentIDRecord) error
}

// relayPaymentInstrumentIDRecord is what relayPaymentInstrumentID keeps of each ActivatePaymentInstrument response.
type relayPaymentInstrumentIDRecord struct {
	ReferenceID   string
	Status        string
	CorrelationID string
	Message       string
}

// relayPaymentInstrumentIDLedgerAccountQuery passes records to acme.ledger.v1.LedgerAccountQueryService.
type relayPaymentInstrumentIDLedgerAccountQuery struct {
	client ledgerv1.LedgerAccountQueryServiceClient
}

func (s relayPaymentInstrumentIDLedgerAccountQuery) Push(ctx context.Context, rec relayPaymentInstrumentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizeLedgerAccounts, &ledgerv1.SummarizeLedgerAccountsRequest{Details: &ledgerv1.SummarizeLedgerAccountsRequest_Details{Format: rec.ReferenceID}})
	return err
}

// relayPaymentInstrumentIDPageComposition sends records to acme.webbff.v1.PageCompositionService.
type relayPaymentInstrumentIDPageComposition struct {
	client webbffv1.PageCompositionServiceClient
}

func (s relayPaymentInstrumentIDPageComposition) Push(ctx context.Context, rec relayPaymentInstrumentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreatePageComposition, &webbffv1.CreatePageCompositionRequest{PageComposition: &webbffv1.PageComposition{Notes: rec.Status}})
	return err
}

// relayPaymentInstrumentIDJobOpeningQuery writes records to acme.recruiting.v1.JobOpeningQueryService.
type relayPaymentInstrumentIDJobOpeningQuery struct {
	client recruitingv1.JobOpeningQueryServiceClient
}

func (s relayPaymentInstrumentIDJobOpeningQuery) Push(ctx context.Context, rec relayPaymentInstrumentIDRecord) error {
	_, err := s.client.LookupJobOpening(ctx, &recruitingv1.LookupJobOpeningRequest{JobOpeningId: rec.CorrelationID})
	return err
}

// relayPaymentInstrumentIDOrderNoteApproval hands records to acme.orders.v1.OrderNoteApprovalService.
type relayPaymentInstrumentIDOrderNoteApproval struct {
	client ordersv1.OrderNoteApprovalServiceClient
}

func (s relayPaymentInstrumentIDOrderNoteApproval) Push(ctx context.Context, rec relayPaymentInstrumentIDRecord) error {
	_, err := s.client.ApproveOrderNote(ctx, &ordersv1.ApproveOrderNoteRequest{Details: &ordersv1.ApproveOrderNoteRequest_Details{Comment: rec.CorrelationID}})
	return err
}
