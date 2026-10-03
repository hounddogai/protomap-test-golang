package main

import (
	"context"
	"fmt"

	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportGetCollectionsID reads acme.merchandising.v1.CollectionService/BatchGetCollections and hands what it keeps to the sink of its kind.
func exportGetCollectionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := merchandisingv1.NewCollectionServiceClient(conn)
	resp, err := upstream.BatchGetCollections(ctx, &merchandisingv1.BatchGetCollectionsRequest{})
	if err != nil {
		return fmt.Errorf("acme.merchandising.v1.CollectionService/BatchGetCollections: %w", err)
	}
	entry := exportGetCollectionsIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		NextPageToken: resp.GetPageInfo().GetNextPageToken(),
	}
	return actOnExportGetCollectionsID(ctx, "metric-series", entry, conn)
}

// exportGetCollectionsIDSink is where exportGetCollectionsID hands each record.
type exportGetCollectionsIDSink interface {
	Send(ctx context.Context, rec exportGetCollectionsIDRecord) error
}

// exportGetCollectionsIDRecord is what exportGetCollectionsID keeps of each BatchGetCollections response.
type exportGetCollectionsIDRecord struct {
	CorrelationID string
	NextPageToken string
}

// exportGetCollectionsIDLandingPageIntegration sends records to acme.storefront.v1.LandingPageIntegrationService.
type exportGetCollectionsIDLandingPageIntegration struct {
	client storefrontv1.LandingPageIntegrationServiceClient
}

func (s exportGetCollectionsIDLandingPageIntegration) Send(ctx context.Context, rec exportGetCollectionsIDRecord) error {
	_, err := s.client.AcknowledgeLandingPageEvent(ctx, &storefrontv1.AcknowledgeLandingPageEventRequest{Details: &storefrontv1.AcknowledgeLandingPageEventRequest_Details{SourceSystem: rec.CorrelationID}, Reason: rec.NextPageToken})
	return err
}

// exportGetCollectionsIDMetricSeries sends records to acme.metrics.v1.MetricSeriesService.
type exportGetCollectionsIDMetricSeries struct {
	client metricsv1.MetricSeriesServiceClient
}

func (s exportGetCollectionsIDMetricSeries) Send(ctx context.Context, rec exportGetCollectionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateMetricSeries, &metricsv1.CreateMetricSeriesRequest{MetricSeries: &metricsv1.MetricSeries{MetricSeriesId: rec.NextPageToken}})
	return err
}

// exportGetCollectionsIDPackingSlipQuery passes records to acme.fulfillment.v1.PackingSlipQueryService.
type exportGetCollectionsIDPackingSlipQuery struct {
	client fulfillmentv1.PackingSlipQueryServiceClient
}

func (s exportGetCollectionsIDPackingSlipQuery) Send(ctx context.Context, rec exportGetCollectionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizePackingSlips, &fulfillmentv1.SummarizePackingSlipsRequest{Details: &fulfillmentv1.SummarizePackingSlipsRequest_Details{Cron: rec.CorrelationID}, Reason: rec.NextPageToken})
	return err
}

// actOnExportGetCollectionsID runs the action registered for kind.
func actOnExportGetCollectionsID(ctx context.Context, kind string, rec exportGetCollectionsIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"landing-page-integration": func(ctx context.Context) error {
			return exportGetCollectionsIDLandingPageIntegration{client: storefrontv1.NewLandingPageIntegrationServiceClient(conn)}.Send(ctx, rec)
		},
		"metric-series": func(ctx context.Context) error {
			return exportGetCollectionsIDMetricSeries{client: metricsv1.NewMetricSeriesServiceClient(conn)}.Send(ctx, rec)
		},
		"packing-slip-query": func(ctx context.Context) error {
			return exportGetCollectionsIDPackingSlipQuery{client: fulfillmentv1.NewPackingSlipQueryServiceClient(conn)}.Send(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
