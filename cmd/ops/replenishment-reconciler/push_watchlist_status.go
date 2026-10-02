package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushWatchlistStatus reads acme.fraud.v1.WatchlistLifecycleService/ReinstateWatchlist and hands what it keeps to the sink of its kind.
func pushWatchlistStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := fraudv1.NewWatchlistLifecycleServiceClient(conn)
	got, err := origin.ReinstateWatchlist(ctx, &fraudv1.ReinstateWatchlistRequest{WatchlistId: "nightly-push-watchlist-status"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.WatchlistLifecycleService/ReinstateWatchlist: %w", err)
	}
	record := pushWatchlistStatusRecord{
		Status: text.Normalize(got.GetResult().GetStatus()),
		Name:   got.GetWatchlist().GetName(),
	}
	registry := map[string]pushWatchlistStatusDestination{}
	for _, entry := range []struct {
		kind string
		sink pushWatchlistStatusDestination
	}{
		{"gift-card-validation", pushWatchlistStatusGiftCardValidation{client: giftcardsv1.NewGiftCardValidationServiceClient(conn)}},
		{"order-query", pushWatchlistStatusOrderQuery{client: ordersv1.NewOrderQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["order-query"].Forward(ctx, record)
}

// pushWatchlistStatusDestination is where pushWatchlistStatus hands each record.
type pushWatchlistStatusDestination interface {
	Forward(ctx context.Context, rec pushWatchlistStatusRecord) error
}

// pushWatchlistStatusRecord is what pushWatchlistStatus keeps of each ReinstateWatchlist response.
type pushWatchlistStatusRecord struct {
	Status string
	Name   string
}

// pushWatchlistStatusGiftCardValidation writes records to acme.giftcards.v1.GiftCardValidationService.
type pushWatchlistStatusGiftCardValidation struct {
	client giftcardsv1.GiftCardValidationServiceClient
}

func (s pushWatchlistStatusGiftCardValidation) Forward(ctx context.Context, rec pushWatchlistStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewGiftCard, &giftcardsv1.PreviewGiftCardRequest{Details: &giftcardsv1.PreviewGiftCardRequest_Details{Locale: rec.Name}, GiftCard: &giftcardsv1.GiftCard{CurrencyCode: rec.Status}})
	return err
}

// pushWatchlistStatusOrderQuery passes records to acme.orders.v1.OrderQueryService.
type pushWatchlistStatusOrderQuery struct {
	client ordersv1.OrderQueryServiceClient
}

func (s pushWatchlistStatusOrderQuery) Forward(ctx context.Context, rec pushWatchlistStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseOrders, &ordersv1.BrowseOrdersRequest{Filter: &ordersv1.BrowseOrdersRequest_Filter{Query: rec.Status}, OrderBy: rec.Name})
	return err
}
