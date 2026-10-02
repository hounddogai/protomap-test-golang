package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncMetricSeriesStatus reads acme.metrics.v1.MetricSeriesQueryService/LookupMetricSeries and hands what it keeps to the sink of its kind.
func syncMetricSeriesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := metricsv1.NewMetricSeriesQueryServiceClient(conn)
	reply, err := origin.LookupMetricSeries(ctx, &metricsv1.LookupMetricSeriesRequest{MetricSeriesId: "nightly-sync-metric-series-status"})
	if err != nil {
		return fmt.Errorf("acme.metrics.v1.MetricSeriesQueryService/LookupMetricSeries: %w", err)
	}
	record := syncMetricSeriesStatusRecord{
		Status:         reply.GetResult().GetStatus(),
		MetricSeriesID: reply.GetMetricSeries().GetMetricSeriesId(),
		Name:           reply.GetMetricSeries().GetName(),
		CorrelationID:  text.Normalize(reply.GetResult().GetCorrelationId()),
	}
	sinks := map[string]syncMetricSeriesStatusSink{
		"loan-application-calculation": syncMetricSeriesStatusLoanApplicationCalculation{client: lendingv1.NewLoanApplicationCalculationServiceClient(conn)},
		"payment-intent-approval":      syncMetricSeriesStatusPaymentIntentApproval{client: checkoutv1.NewPaymentIntentApprovalServiceClient(conn)},
		"consent-record-workflow":      syncMetricSeriesStatusConsentRecordWorkflow{client: customersv1.NewConsentRecordWorkflowServiceClient(conn)},
		"product-review-validation":    syncMetricSeriesStatusProductReviewValidation{client: reviewsv1.NewProductReviewValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "product-review-validation" {
			continue
		}
		if err := sink.Write(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// syncMetricSeriesStatusSink is where syncMetricSeriesStatus hands each record.
type syncMetricSeriesStatusSink interface {
	Write(ctx context.Context, rec syncMetricSeriesStatusRecord) error
}

// syncMetricSeriesStatusRecord is what syncMetricSeriesStatus keeps of each LookupMetricSeries response.
type syncMetricSeriesStatusRecord struct {
	Status         string
	MetricSeriesID string
	Name           string
	CorrelationID  string
}

// syncMetricSeriesStatusLoanApplicationCalculation passes records to acme.lending.v1.LoanApplicationCalculationService.
type syncMetricSeriesStatusLoanApplicationCalculation struct {
	client lendingv1.LoanApplicationCalculationServiceClient
}

func (s syncMetricSeriesStatusLoanApplicationCalculation) Write(ctx context.Context, rec syncMetricSeriesStatusRecord) error {
	_, err := s.client.GetLoanApplicationRates(ctx, &lendingv1.GetLoanApplicationRatesRequest{LoanApplicationId: rec.CorrelationID})
	return err
}

// syncMetricSeriesStatusPaymentIntentApproval sends records to acme.checkout.v1.PaymentIntentApprovalService.
type syncMetricSeriesStatusPaymentIntentApproval struct {
	client checkoutv1.PaymentIntentApprovalServiceClient
}

func (s syncMetricSeriesStatusPaymentIntentApproval) Write(ctx context.Context, rec syncMetricSeriesStatusRecord) error {
	_, err := s.client.ListPendingPaymentIntents(ctx, &checkoutv1.ListPendingPaymentIntentsRequest{Filter: &checkoutv1.ListPendingPaymentIntentsRequest_Filter{Region: rec.Name, OwnerId: rec.CorrelationID}})
	return err
}

// syncMetricSeriesStatusConsentRecordWorkflow sends records to acme.customers.v1.ConsentRecordWorkflowService.
type syncMetricSeriesStatusConsentRecordWorkflow struct {
	client customersv1.ConsentRecordWorkflowServiceClient
}

func (s syncMetricSeriesStatusConsentRecordWorkflow) Write(ctx context.Context, rec syncMetricSeriesStatusRecord) error {
	_, err := s.client.CancelConsentRecordWorkflow(ctx, &customersv1.CancelConsentRecordWorkflowRequest{Details: &customersv1.CancelConsentRecordWorkflowRequest_Details{Step: rec.MetricSeriesID}, ConsentRecord: &customersv1.ConsentRecord{CorrelationId: rec.CorrelationID}})
	return err
}

// syncMetricSeriesStatusProductReviewValidation passes records to acme.reviews.v1.ProductReviewValidationService.
type syncMetricSeriesStatusProductReviewValidation struct {
	client reviewsv1.ProductReviewValidationServiceClient
}

func (s syncMetricSeriesStatusProductReviewValidation) Write(ctx context.Context, rec syncMetricSeriesStatusRecord) error {
	_, err := s.client.GetProductReviewRules(ctx, &reviewsv1.GetProductReviewRulesRequest{ProductReviewId: rec.Status})
	return err
}
