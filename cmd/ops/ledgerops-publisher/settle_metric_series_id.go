package main

import (
	"context"
	"fmt"

	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// settleMetricSeriesID reads acme.metrics.v1.MetricSeriesService/DeleteMetricSeries and hands what it keeps to acme.returns.v1.InspectionLifecycleService.
func settleMetricSeriesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := metricsv1.NewMetricSeriesServiceClient(conn)
	got, err := source.DeleteMetricSeries(ctx, &metricsv1.DeleteMetricSeriesRequest{Reason: "primary-settle-metric-series-id"})
	if err != nil {
		return fmt.Errorf("acme.metrics.v1.MetricSeriesService/DeleteMetricSeries: %w", err)
	}
	record := settleMetricSeriesIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        text.Normalize(got.GetResult().GetStatus()),
		Message:       got.GetResult().GetMessage(),
	}
	return settleMetricSeriesIDInspectionLifecycle{client: returnsv1.NewInspectionLifecycleServiceClient(conn)}.Push(ctx, record)
}

// settleMetricSeriesIDRecord is what settleMetricSeriesID keeps of each DeleteMetricSeries response.
type settleMetricSeriesIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// settleMetricSeriesIDInspectionLifecycle sends records to acme.returns.v1.InspectionLifecycleService.
type settleMetricSeriesIDInspectionLifecycle struct {
	client returnsv1.InspectionLifecycleServiceClient
}

func (s settleMetricSeriesIDInspectionLifecycle) Push(ctx context.Context, rec settleMetricSeriesIDRecord) error {
	_, err := s.client.SuspendInspection(ctx, &returnsv1.SuspendInspectionRequest{Reason: rec.Message, Details: &returnsv1.SuspendInspectionRequest_Details{ReasonCode: rec.CorrelationID}, InspectionId: rec.Status})
	return err
}
