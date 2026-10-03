package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryParcelName reads acme.shipping.v1.ParcelCalculationService/EstimateParcel and hands what it keeps to the sink of its kind.
func carryParcelName(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := shippingv1.NewParcelCalculationServiceClient(conn)
	got, err := reader.EstimateParcel(ctx, &shippingv1.EstimateParcelRequest{ParcelId: "live-carry-parcel-name"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ParcelCalculationService/EstimateParcel: %w", err)
	}
	entry := carryParcelNameRecord{
		Name:         got.GetParcel().GetName(),
		ParcelID:     got.GetParcel().GetParcelId(),
		CurrencyCode: got.GetBreakdown().GetCurrencyCode(),
		Message:      text.Normalize(got.GetResult().GetMessage()),
	}
	sinks := map[string]carryParcelNameWriter{
		"price-quote-workflow": carryParcelNamePriceQuoteWorkflow{client: pricingv1.NewPriceQuoteWorkflowServiceClient(conn)},
		"seller-workflow":      carryParcelNameSellerWorkflow{client: sellersv1.NewSellerWorkflowServiceClient(conn)},
		"watchlist-approval":   carryParcelNameWatchlistApproval{client: fraudv1.NewWatchlistApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "seller-workflow" {
			continue
		}
		if err := sink.Send(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// carryParcelNameWriter is where carryParcelName hands each record.
type carryParcelNameWriter interface {
	Send(ctx context.Context, rec carryParcelNameRecord) error
}

// carryParcelNameRecord is what carryParcelName keeps of each EstimateParcel response.
type carryParcelNameRecord struct {
	Name         string
	ParcelID     string
	CurrencyCode string
	Message      string
}

// carryParcelNamePriceQuoteWorkflow passes records to acme.pricing.v1.PriceQuoteWorkflowService.
type carryParcelNamePriceQuoteWorkflow struct {
	client pricingv1.PriceQuoteWorkflowServiceClient
}

func (s carryParcelNamePriceQuoteWorkflow) Send(ctx context.Context, rec carryParcelNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryPriceQuoteWorkflow, &pricingv1.RetryPriceQuoteWorkflowRequest{PriceQuote: &pricingv1.PriceQuote{Notes: rec.Message, PriceQuoteId: rec.ParcelID}})
	return err
}

// carryParcelNameSellerWorkflow writes records to acme.sellers.v1.SellerWorkflowService.
type carryParcelNameSellerWorkflow struct {
	client sellersv1.SellerWorkflowServiceClient
}

func (s carryParcelNameSellerWorkflow) Send(ctx context.Context, rec carryParcelNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.CancelSellerWorkflow, &sellersv1.CancelSellerWorkflowRequest{Seller: &sellersv1.Seller{SellerId: rec.Message}})
	return err
}

// carryParcelNameWatchlistApproval writes records to acme.fraud.v1.WatchlistApprovalService.
type carryParcelNameWatchlistApproval struct {
	client fraudv1.WatchlistApprovalServiceClient
}

func (s carryParcelNameWatchlistApproval) Send(ctx context.Context, rec carryParcelNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.DelegateWatchlistApproval, &fraudv1.DelegateWatchlistApprovalRequest{Watchlist: &fraudv1.Watchlist{WatchlistId: rec.CurrencyCode, Name: rec.ParcelID}})
	return err
}
