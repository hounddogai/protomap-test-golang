package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffMetricSeriesName reads acme.metrics.v1.MetricSeriesValidationService/NormalizeMetricSeries and hands what it keeps to the sink of its kind.
func handOffMetricSeriesName(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := metricsv1.NewMetricSeriesValidationServiceClient(conn)
	reply, err := upstream.NormalizeMetricSeries(ctx, &metricsv1.NormalizeMetricSeriesRequest{Reason: "main-hand-off-metric-series-name"})
	if err != nil {
		return fmt.Errorf("acme.metrics.v1.MetricSeriesValidationService/NormalizeMetricSeries: %w", err)
	}
	record := handOffMetricSeriesNameRecord{
		Name:           reply.GetMetricSeries().GetName(),
		MetricSeriesID: reply.GetMetricSeries().GetMetricSeriesId(),
		Message:        reply.GetResult().GetMessage(),
		ReferenceID:    text.Normalize(reply.GetOutcome().GetReferenceId()),
	}
	return dispatchHandOffMetricSeriesName(ctx, "job-opening-calculation", record, conn)
}

// handOffMetricSeriesNameDestination is where handOffMetricSeriesName hands each record.
type handOffMetricSeriesNameDestination interface {
	Apply(ctx context.Context, rec handOffMetricSeriesNameRecord) error
}

// handOffMetricSeriesNameRecord is what handOffMetricSeriesName keeps of each NormalizeMetricSeries response.
type handOffMetricSeriesNameRecord struct {
	Name           string
	MetricSeriesID string
	Message        string
	ReferenceID    string
}

// handOffMetricSeriesNamePreferenceLifecycle passes records to acme.customers.v1.PreferenceLifecycleService.
type handOffMetricSeriesNamePreferenceLifecycle struct {
	client customersv1.PreferenceLifecycleServiceClient
}

func (s handOffMetricSeriesNamePreferenceLifecycle) Apply(ctx context.Context, rec handOffMetricSeriesNameRecord) error {
	_, err := s.client.ExpirePreference(ctx, &customersv1.ExpirePreferenceRequest{PreferenceId: rec.Name})
	return err
}

// handOffMetricSeriesNameReviewModerationValidation writes records to acme.reviews.v1.ReviewModerationValidationService.
type handOffMetricSeriesNameReviewModerationValidation struct {
	client reviewsv1.ReviewModerationValidationServiceClient
}

func (s handOffMetricSeriesNameReviewModerationValidation) Apply(ctx context.Context, rec handOffMetricSeriesNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.ScoreReviewModeration, &reviewsv1.ScoreReviewModerationRequest{Reason: rec.ReferenceID, ReviewModeration: &reviewsv1.ReviewModeration{ReviewModerationId: rec.Message}, ReviewModerationId: rec.Name})
	return err
}

// handOffMetricSeriesNameJobOpeningCalculation passes records to acme.recruiting.v1.JobOpeningCalculationService.
type handOffMetricSeriesNameJobOpeningCalculation struct {
	client recruitingv1.JobOpeningCalculationServiceClient
}

func (s handOffMetricSeriesNameJobOpeningCalculation) Apply(ctx context.Context, rec handOffMetricSeriesNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateJobOpening, &recruitingv1.CalculateJobOpeningRequest{JobOpening: &recruitingv1.JobOpening{Number: rec.Name, Notes: rec.Message}, JobOpeningId: rec.ReferenceID})
	return err
}

// handOffMetricSeriesNameLogOnly only logs, for kinds no service takes yet.
type handOffMetricSeriesNameLogOnly struct{}

func (handOffMetricSeriesNameLogOnly) Apply(ctx context.Context, rec handOffMetricSeriesNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// dispatchHandOffMetricSeriesName picks the writer of a kind and runs it.
func dispatchHandOffMetricSeriesName(ctx context.Context, kind string, rec handOffMetricSeriesNameRecord, conn grpc.ClientConnInterface) error {
	write := handOffMetricSeriesNameLogOnly{}.Apply
	switch kind {
	case "preference-lifecycle":
		write = handOffMetricSeriesNamePreferenceLifecycle{client: customersv1.NewPreferenceLifecycleServiceClient(conn)}.Apply
	case "review-moderation-validation":
		write = handOffMetricSeriesNameReviewModerationValidation{client: reviewsv1.NewReviewModerationValidationServiceClient(conn)}.Apply
	case "job-opening-calculation":
		write = handOffMetricSeriesNameJobOpeningCalculation{client: recruitingv1.NewJobOpeningCalculationServiceClient(conn)}.Apply
	}
	return write(ctx, rec)
}
