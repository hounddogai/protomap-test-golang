package main

import (
	"context"
	"fmt"

	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	performersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/performers/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	"google.golang.org/grpc"
)

// forwardCurrencyRateID reads acme.pricing.v1.CurrencyRateValidationService/NormalizeCurrencyRate and hands what it keeps to the sink of its kind.
func forwardCurrencyRateID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := pricingv1.NewCurrencyRateValidationServiceClient(conn)
	reply, err := origin.NormalizeCurrencyRate(ctx, &pricingv1.NormalizeCurrencyRateRequest{Reason: "current-forward-currency-rate-id"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.CurrencyRateValidationService/NormalizeCurrencyRate: %w", err)
	}
	entry := forwardCurrencyRateIDRecord{
		CorrelationID:  reply.GetResult().GetCorrelationId(),
		Message:        reply.GetResult().GetMessage(),
		OutcomeMessage: reply.GetOutcome().GetMessage(),
		CurrencyRateID: reply.GetCurrencyRate().GetCurrencyRateId(),
	}
	sinks := map[string]forwardCurrencyRateIDWriter{
		"performer":           forwardCurrencyRateIDPerformer{client: performersv1.NewPerformerServiceClient(conn)},
		"refund-calculation":  forwardCurrencyRateIDRefundCalculation{client: paymentsv1.NewRefundCalculationServiceClient(conn)},
		"document-validation": forwardCurrencyRateIDDocumentValidation{client: documentsv1.NewDocumentValidationServiceClient(conn)},
		"metric-series":       forwardCurrencyRateIDMetricSeries{client: metricsv1.NewMetricSeriesServiceClient(conn)},
	}
	return routeForwardCurrencyRateID(ctx, "metric-series", entry, sinks)
}

// forwardCurrencyRateIDWriter is where forwardCurrencyRateID hands each record.
type forwardCurrencyRateIDWriter interface {
	Apply(ctx context.Context, rec forwardCurrencyRateIDRecord) error
}

// forwardCurrencyRateIDRecord is what forwardCurrencyRateID keeps of each NormalizeCurrencyRate response.
type forwardCurrencyRateIDRecord struct {
	CorrelationID  string
	Message        string
	OutcomeMessage string
	CurrencyRateID string
}

// forwardCurrencyRateIDPerformer writes records to acme.performers.v1.PerformerService.
type forwardCurrencyRateIDPerformer struct {
	client performersv1.PerformerServiceClient
}

func (s forwardCurrencyRateIDPerformer) Apply(ctx context.Context, rec forwardCurrencyRateIDRecord) error {
	_, err := s.client.UpdatePerformer(ctx, &performersv1.UpdatePerformerRequest{Performer: &performersv1.Performer{PerformerId: rec.OutcomeMessage}})
	return err
}

// forwardCurrencyRateIDRefundCalculation hands records to acme.payments.v1.RefundCalculationService.
type forwardCurrencyRateIDRefundCalculation struct {
	client paymentsv1.RefundCalculationServiceClient
}

func (s forwardCurrencyRateIDRefundCalculation) Apply(ctx context.Context, rec forwardCurrencyRateIDRecord) error {
	_, err := s.client.RecalculateRefunds(ctx, &paymentsv1.RecalculateRefundsRequest{RefundId: rec.Message, Refund: &paymentsv1.Refund{Notes: rec.CurrencyRateID}, Reason: rec.CorrelationID})
	return err
}

// forwardCurrencyRateIDDocumentValidation hands records to acme.documents.v1.DocumentValidationService.
type forwardCurrencyRateIDDocumentValidation struct {
	client documentsv1.DocumentValidationServiceClient
}

func (s forwardCurrencyRateIDDocumentValidation) Apply(ctx context.Context, rec forwardCurrencyRateIDRecord) error {
	_, err := s.client.ValidateDocument(ctx, &documentsv1.ValidateDocumentRequest{Document: &documentsv1.Document{DocumentId: rec.OutcomeMessage, Notes: rec.CorrelationID}, Reason: rec.Message})
	return err
}

// forwardCurrencyRateIDMetricSeries sends records to acme.metrics.v1.MetricSeriesService.
type forwardCurrencyRateIDMetricSeries struct {
	client metricsv1.MetricSeriesServiceClient
}

func (s forwardCurrencyRateIDMetricSeries) Apply(ctx context.Context, rec forwardCurrencyRateIDRecord) error {
	_, err := s.client.GetMetricSeries(ctx, &metricsv1.GetMetricSeriesRequest{MetricSeriesId: rec.Message})
	return err
}

// routeForwardCurrencyRateID hands a record to the sink registered for kind.
func routeForwardCurrencyRateID(ctx context.Context, kind string, rec forwardCurrencyRateIDRecord, sinks map[string]forwardCurrencyRateIDWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Apply(ctx, rec)
}
