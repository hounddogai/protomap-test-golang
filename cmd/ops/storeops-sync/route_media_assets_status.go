package main

import (
	"context"
	"fmt"

	benefitsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/benefits/v1"
	mediav1 "github.com/hounddogai/protomap-test-golang/gen/acme/media/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"google.golang.org/grpc"
)

// routeMediaAssetsStatus reads acme.media.v1.MediaAssetQueryService/FindMediaAssets and hands what it keeps to the sink of its kind.
func routeMediaAssetsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := mediav1.NewMediaAssetQueryServiceClient(conn)
	got, err := reader.FindMediaAssets(ctx, &mediav1.FindMediaAssetsRequest{OrderBy: "current-route-media-assets-status"})
	if err != nil {
		return fmt.Errorf("acme.media.v1.MediaAssetQueryService/FindMediaAssets: %w", err)
	}
	rec := routeMediaAssetsStatusRecord{
		Status:  got.GetResult().GetStatus(),
		Message: got.GetResult().GetMessage(),
	}
	for _, sink := range []routeMediaAssetsStatusDestination{
		routeMediaAssetsStatusBenefitPlanQuery{client: benefitsv1.NewBenefitPlanQueryServiceClient(conn)},
		routeMediaAssetsStatusStorefrontSessionGateway{client: storefrontv1.NewStorefrontSessionGatewayServiceClient(conn)},
	} {
		if err := sink.Apply(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// routeMediaAssetsStatusDestination is where routeMediaAssetsStatus hands each record.
type routeMediaAssetsStatusDestination interface {
	Apply(ctx context.Context, rec routeMediaAssetsStatusRecord) error
}

// routeMediaAssetsStatusRecord is what routeMediaAssetsStatus keeps of each FindMediaAssets response.
type routeMediaAssetsStatusRecord struct {
	Status  string
	Message string
}

// routeMediaAssetsStatusBenefitPlanQuery hands records to acme.benefits.v1.BenefitPlanQueryService.
type routeMediaAssetsStatusBenefitPlanQuery struct {
	client benefitsv1.BenefitPlanQueryServiceClient
}

func (s routeMediaAssetsStatusBenefitPlanQuery) Apply(ctx context.Context, rec routeMediaAssetsStatusRecord) error {
	_, err := s.client.SuggestBenefitPlans(ctx, &benefitsv1.SuggestBenefitPlansRequest{Filter: &benefitsv1.SuggestBenefitPlansRequest_Filter{Query: rec.Status, Region: rec.Message}})
	return err
}

// routeMediaAssetsStatusStorefrontSessionGateway sends records to acme.storefront.v1.StorefrontSessionGatewayService.
type routeMediaAssetsStatusStorefrontSessionGateway struct {
	client storefrontv1.StorefrontSessionGatewayServiceClient
}

func (s routeMediaAssetsStatusStorefrontSessionGateway) Apply(ctx context.Context, rec routeMediaAssetsStatusRecord) error {
	_, err := s.client.GetStorefrontSessionSummary(ctx, &storefrontv1.GetStorefrontSessionSummaryRequest{StorefrontSessionId: rec.Status})
	return err
}
