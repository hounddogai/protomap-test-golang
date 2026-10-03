package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffPaymentInstrumentCode reads acme.payments.v1.PaymentInstrumentCalculationService/EstimatePaymentInstrument and hands what it keeps to the sink of its kind.
func handOffPaymentInstrumentCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := paymentsv1.NewPaymentInstrumentCalculationServiceClient(conn)
	resp, err := upstream.EstimatePaymentInstrument(ctx, &paymentsv1.EstimatePaymentInstrumentRequest{Reason: "current-hand-off-payment-instrument-code"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentInstrumentCalculationService/EstimatePaymentInstrument: %w", err)
	}
	entry := handOffPaymentInstrumentCodeRecord{
		CurrencyCode: text.Normalize(resp.GetPaymentInstrument().GetCurrencyCode()),
		Message:      resp.GetResult().GetMessage(),
	}
	return dispatchHandOffPaymentInstrumentCode(ctx, "preference-reporting", entry, conn)
}

// handOffPaymentInstrumentCodeTarget is where handOffPaymentInstrumentCode hands each record.
type handOffPaymentInstrumentCodeTarget interface {
	Forward(ctx context.Context, rec handOffPaymentInstrumentCodeRecord) error
}

// handOffPaymentInstrumentCodeRecord is what handOffPaymentInstrumentCode keeps of each EstimatePaymentInstrument response.
type handOffPaymentInstrumentCodeRecord struct {
	CurrencyCode string
	Message      string
}

// handOffPaymentInstrumentCodeSynonymValidation passes records to acme.search.v1.SynonymValidationService.
type handOffPaymentInstrumentCodeSynonymValidation struct {
	client searchv1.SynonymValidationServiceClient
}

func (s handOffPaymentInstrumentCodeSynonymValidation) Forward(ctx context.Context, rec handOffPaymentInstrumentCodeRecord) error {
	_, err := s.client.NormalizeSynonym(ctx, &searchv1.NormalizeSynonymRequest{SynonymId: rec.Message})
	return err
}

// handOffPaymentInstrumentCodePreferenceReporting writes records to acme.customers.v1.PreferenceReportingService.
type handOffPaymentInstrumentCodePreferenceReporting struct {
	client customersv1.PreferenceReportingServiceClient
}

func (s handOffPaymentInstrumentCodePreferenceReporting) Forward(ctx context.Context, rec handOffPaymentInstrumentCodeRecord) error {
	_, err := s.client.GeneratePreferenceReport(ctx, &customersv1.GeneratePreferenceReportRequest{PreferenceId: rec.Message})
	return err
}

// handOffPaymentInstrumentCodeTrackingEventValidation sends records to acme.shipping.v1.TrackingEventValidationService.
type handOffPaymentInstrumentCodeTrackingEventValidation struct {
	client shippingv1.TrackingEventValidationServiceClient
}

func (s handOffPaymentInstrumentCodeTrackingEventValidation) Forward(ctx context.Context, rec handOffPaymentInstrumentCodeRecord) error {
	_, err := s.client.PreviewTrackingEvent(ctx, &shippingv1.PreviewTrackingEventRequest{Reason: rec.Message, TrackingEvent: &shippingv1.TrackingEvent{Kind: rec.CurrencyCode}})
	return err
}

// handOffPaymentInstrumentCodeLogOnly only logs, for kinds no service takes yet.
type handOffPaymentInstrumentCodeLogOnly struct{}

func (handOffPaymentInstrumentCodeLogOnly) Forward(ctx context.Context, rec handOffPaymentInstrumentCodeRecord) error {
	slog.InfoContext(ctx, "no sink for record", "currencycode", rec.CurrencyCode)
	return nil
}

// dispatchHandOffPaymentInstrumentCode picks the writer of a kind and runs it.
func dispatchHandOffPaymentInstrumentCode(ctx context.Context, kind string, rec handOffPaymentInstrumentCodeRecord, conn grpc.ClientConnInterface) error {
	write := handOffPaymentInstrumentCodeLogOnly{}.Forward
	switch kind {
	case "synonym-validation":
		write = handOffPaymentInstrumentCodeSynonymValidation{client: searchv1.NewSynonymValidationServiceClient(conn)}.Forward
	case "preference-reporting":
		write = handOffPaymentInstrumentCodePreferenceReporting{client: customersv1.NewPreferenceReportingServiceClient(conn)}.Forward
	case "tracking-event-validation":
		write = handOffPaymentInstrumentCodeTrackingEventValidation{client: shippingv1.NewTrackingEventValidationServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
