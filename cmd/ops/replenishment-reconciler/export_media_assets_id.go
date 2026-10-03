package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	contractsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/contracts/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	mediav1 "github.com/hounddogai/protomap-test-golang/gen/acme/media/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportMediaAssetsID reads acme.media.v1.MediaAssetCalculationService/RecalculateMediaAssets and hands what it keeps to the sink of its kind.
func exportMediaAssetsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := mediav1.NewMediaAssetCalculationServiceClient(conn)
	resp, err := origin.RecalculateMediaAssets(ctx, &mediav1.RecalculateMediaAssetsRequest{MediaAssetId: "current-export-media-assets-id"})
	if err != nil {
		return fmt.Errorf("acme.media.v1.MediaAssetCalculationService/RecalculateMediaAssets: %w", err)
	}
	rec := exportMediaAssetsIDRecord{
		MediaAssetID:  resp.GetMediaAsset().GetMediaAssetId(),
		Name:          resp.GetMediaAsset().GetName(),
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	for _, sink := range []exportMediaAssetsIDDestination{
		exportMediaAssetsIDShippingQuoteQuery{client: checkoutv1.NewShippingQuoteQueryServiceClient(conn)},
		exportMediaAssetsIDContract{client: contractsv1.NewContractServiceClient(conn)},
		exportMediaAssetsIDFulfillment{client: fulfillmentv1.NewFulfillmentServiceClient(conn)},
	} {
		if err := sink.Send(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// exportMediaAssetsIDDestination is where exportMediaAssetsID hands each record.
type exportMediaAssetsIDDestination interface {
	Send(ctx context.Context, rec exportMediaAssetsIDRecord) error
}

// exportMediaAssetsIDRecord is what exportMediaAssetsID keeps of each RecalculateMediaAssets response.
type exportMediaAssetsIDRecord struct {
	MediaAssetID  string
	Name          string
	Message       string
	CorrelationID string
}

// exportMediaAssetsIDShippingQuoteQuery passes records to acme.checkout.v1.ShippingQuoteQueryService.
type exportMediaAssetsIDShippingQuoteQuery struct {
	client checkoutv1.ShippingQuoteQueryServiceClient
}

func (s exportMediaAssetsIDShippingQuoteQuery) Send(ctx context.Context, rec exportMediaAssetsIDRecord) error {
	_, err := s.client.BrowseShippingQuotes(ctx, &checkoutv1.BrowseShippingQuotesRequest{Filter: &checkoutv1.BrowseShippingQuotesRequest_Filter{Region: rec.Name, Query: rec.CorrelationID}})
	return err
}

// exportMediaAssetsIDContract passes records to acme.contracts.v1.ContractService.
type exportMediaAssetsIDContract struct {
	client contractsv1.ContractServiceClient
}

func (s exportMediaAssetsIDContract) Send(ctx context.Context, rec exportMediaAssetsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListContracts, &contractsv1.ListContractsRequest{Filter: &contractsv1.ListContractsRequest_Filter{Query: rec.Name}, Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}

// exportMediaAssetsIDFulfillment passes records to acme.fulfillment.v1.FulfillmentService.
type exportMediaAssetsIDFulfillment struct {
	client fulfillmentv1.FulfillmentServiceClient
}

func (s exportMediaAssetsIDFulfillment) Send(ctx context.Context, rec exportMediaAssetsIDRecord) error {
	_, err := s.client.UpdateFulfillment(ctx, &fulfillmentv1.UpdateFulfillmentRequest{Fulfillment: &fulfillmentv1.Fulfillment{Notes: rec.MediaAssetID, FulfillmentId: rec.Message}})
	return err
}
