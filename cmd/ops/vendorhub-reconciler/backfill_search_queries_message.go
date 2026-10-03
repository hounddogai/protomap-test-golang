package main

import (
	"context"
	"fmt"
	"log/slog"

	edgegatewayv1 "github.com/hounddogai/protomap-test-golang/gen/acme/edgegateway/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillSearchQueriesMessage reads acme.search.v1.SearchQueryQueryService/FindSearchQueries and hands what it keeps to the sink of its kind.
func backfillSearchQueriesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := searchv1.NewSearchQueryQueryServiceClient(conn)
	resp, err := source.FindSearchQueries(ctx, &searchv1.FindSearchQueriesRequest{OrderBy: "main-backfill-search-queries-message"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchQueryQueryService/FindSearchQueries: %w", err)
	}
	rec := backfillSearchQueriesMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		NextPageToken: resp.GetPageInfo().GetNextPageToken(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return dispatchBackfillSearchQueriesMessage(ctx, "shopper-view-query", rec, conn)
}

// backfillSearchQueriesMessageWriter is where backfillSearchQueriesMessage hands each record.
type backfillSearchQueriesMessageWriter interface {
	Deliver(ctx context.Context, rec backfillSearchQueriesMessageRecord) error
}

// backfillSearchQueriesMessageRecord is what backfillSearchQueriesMessage keeps of each FindSearchQueries response.
type backfillSearchQueriesMessageRecord struct {
	Message       string
	NextPageToken string
	CorrelationID string
}

// backfillSearchQueriesMessageRouteBinding passes records to acme.edgegateway.v1.RouteBindingService.
type backfillSearchQueriesMessageRouteBinding struct {
	client edgegatewayv1.RouteBindingServiceClient
}

func (s backfillSearchQueriesMessageRouteBinding) Deliver(ctx context.Context, rec backfillSearchQueriesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateRouteBinding, &edgegatewayv1.CreateRouteBindingRequest{RequestId: rec.Message, RouteBinding: &edgegatewayv1.RouteBinding{Description: rec.NextPageToken, RouteBindingId: rec.CorrelationID}})
	return err
}

// backfillSearchQueriesMessageShopperViewQuery sends records to acme.storefront.v1.ShopperViewQueryService.
type backfillSearchQueriesMessageShopperViewQuery struct {
	client storefrontv1.ShopperViewQueryServiceClient
}

func (s backfillSearchQueriesMessageShopperViewQuery) Deliver(ctx context.Context, rec backfillSearchQueriesMessageRecord) error {
	_, err := s.client.CountShopperViews(ctx, &storefrontv1.CountShopperViewsRequest{Filter: &storefrontv1.CountShopperViewsRequest_Filter{OwnerId: rec.CorrelationID}})
	return err
}

// backfillSearchQueriesMessageLogOnly only logs, for kinds no service takes yet.
type backfillSearchQueriesMessageLogOnly struct{}

func (backfillSearchQueriesMessageLogOnly) Deliver(ctx context.Context, rec backfillSearchQueriesMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchBackfillSearchQueriesMessage picks the writer of a kind and runs it.
func dispatchBackfillSearchQueriesMessage(ctx context.Context, kind string, rec backfillSearchQueriesMessageRecord, conn grpc.ClientConnInterface) error {
	write := backfillSearchQueriesMessageLogOnly{}.Deliver
	switch kind {
	case "route-binding":
		write = backfillSearchQueriesMessageRouteBinding{client: edgegatewayv1.NewRouteBindingServiceClient(conn)}.Deliver
	case "shopper-view-query":
		write = backfillSearchQueriesMessageShopperViewQuery{client: storefrontv1.NewShopperViewQueryServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
