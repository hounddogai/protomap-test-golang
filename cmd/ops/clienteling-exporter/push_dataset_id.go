package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	datasetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datasets/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	webbffv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webbff/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushDatasetID reads acme.datasets.v1.DatasetQueryService/LookupDataset and hands what it keeps to the sink of its kind.
func pushDatasetID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := datasetsv1.NewDatasetQueryServiceClient(conn)
	resp, err := reader.LookupDataset(ctx, &datasetsv1.LookupDatasetRequest{DatasetId: "primary-push-dataset-id"})
	if err != nil {
		return fmt.Errorf("acme.datasets.v1.DatasetQueryService/LookupDataset: %w", err)
	}
	rec := pushDatasetIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Status:        text.Normalize(resp.GetResult().GetStatus()),
		DatasetID:     text.Normalize(resp.GetDataset().GetDatasetId()),
		Code:          resp.GetDataset().GetCode(),
	}
	return dispatchPushDatasetID(ctx, "price-quote-calculation", rec, conn)
}

// pushDatasetIDSink is where pushDatasetID hands each record.
type pushDatasetIDSink interface {
	Apply(ctx context.Context, rec pushDatasetIDRecord) error
}

// pushDatasetIDRecord is what pushDatasetID keeps of each LookupDataset response.
type pushDatasetIDRecord struct {
	CorrelationID string
	Status        string
	DatasetID     string
	Code          string
}

// pushDatasetIDPageComposition passes records to acme.webbff.v1.PageCompositionService.
type pushDatasetIDPageComposition struct {
	client webbffv1.PageCompositionServiceClient
}

func (s pushDatasetIDPageComposition) Apply(ctx context.Context, rec pushDatasetIDRecord) error {
	_, err := s.client.SearchPageCompositions(ctx, &webbffv1.SearchPageCompositionsRequest{Page: &commonv1.PageRequest{PageToken: rec.Code}})
	return err
}

// pushDatasetIDPriceQuoteCalculation writes records to acme.pricing.v1.PriceQuoteCalculationService.
type pushDatasetIDPriceQuoteCalculation struct {
	client pricingv1.PriceQuoteCalculationServiceClient
}

func (s pushDatasetIDPriceQuoteCalculation) Apply(ctx context.Context, rec pushDatasetIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.QuotePriceQuote, &pricingv1.QuotePriceQuoteRequest{PriceQuote: &pricingv1.PriceQuote{PriceQuoteId: rec.CorrelationID}})
	return err
}

// pushDatasetIDFeatureFlag sends records to acme.featureflags.v1.FeatureFlagService.
type pushDatasetIDFeatureFlag struct {
	client featureflagsv1.FeatureFlagServiceClient
}

func (s pushDatasetIDFeatureFlag) Apply(ctx context.Context, rec pushDatasetIDRecord) error {
	_, err := s.client.CloneFeatureFlag(ctx, &featureflagsv1.CloneFeatureFlagRequest{FeatureFlag: &featureflagsv1.FeatureFlag{FeatureFlagId: rec.Status}, RequestId: rec.DatasetID})
	return err
}

// pushDatasetIDLogOnly only logs, for kinds no service takes yet.
type pushDatasetIDLogOnly struct{}

func (pushDatasetIDLogOnly) Apply(ctx context.Context, rec pushDatasetIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchPushDatasetID picks the writer of a kind and runs it.
func dispatchPushDatasetID(ctx context.Context, kind string, rec pushDatasetIDRecord, conn grpc.ClientConnInterface) error {
	write := pushDatasetIDLogOnly{}.Apply
	switch kind {
	case "page-composition":
		write = pushDatasetIDPageComposition{client: webbffv1.NewPageCompositionServiceClient(conn)}.Apply
	case "price-quote-calculation":
		write = pushDatasetIDPriceQuoteCalculation{client: pricingv1.NewPriceQuoteCalculationServiceClient(conn)}.Apply
	case "feature-flag":
		write = pushDatasetIDFeatureFlag{client: featureflagsv1.NewFeatureFlagServiceClient(conn)}.Apply
	}
	return write(ctx, rec)
}
