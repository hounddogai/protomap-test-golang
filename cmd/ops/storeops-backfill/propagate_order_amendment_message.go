package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	yardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/yards/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateOrderAmendmentMessage reads acme.orders.v1.OrderAmendmentCalculationService/EstimateOrderAmendment and hands what it keeps to the sink of its kind.
func propagateOrderAmendmentMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ordersv1.NewOrderAmendmentCalculationServiceClient(conn)
	got, err := source.EstimateOrderAmendment(ctx, &ordersv1.EstimateOrderAmendmentRequest{OrderAmendmentId: "main-propagate-order-amendment-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderAmendmentCalculationService/EstimateOrderAmendment: %w", err)
	}
	record := propagateOrderAmendmentMessageRecord{
		Message:          text.Normalize(got.GetResult().GetMessage()),
		OrderAmendmentID: got.GetOrderAmendment().GetOrderAmendmentId(),
		Number:           got.GetOrderAmendment().GetNumber(),
	}
	registry := map[string]propagateOrderAmendmentMessageTarget{}
	for _, entry := range []struct {
		kind string
		sink propagateOrderAmendmentMessageTarget
	}{
		{"price-override-lifecycle", propagateOrderAmendmentMessagePriceOverrideLifecycle{client: pricingv1.NewPriceOverrideLifecycleServiceClient(conn)}},
		{"packing-slip-query", propagateOrderAmendmentMessagePackingSlipQuery{client: fulfillmentv1.NewPackingSlipQueryServiceClient(conn)}},
		{"yard-query", propagateOrderAmendmentMessageYardQuery{client: yardsv1.NewYardQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["price-override-lifecycle"].Deliver(ctx, record)
}

// propagateOrderAmendmentMessageTarget is where propagateOrderAmendmentMessage hands each record.
type propagateOrderAmendmentMessageTarget interface {
	Deliver(ctx context.Context, rec propagateOrderAmendmentMessageRecord) error
}

// propagateOrderAmendmentMessageRecord is what propagateOrderAmendmentMessage keeps of each EstimateOrderAmendment response.
type propagateOrderAmendmentMessageRecord struct {
	Message          string
	OrderAmendmentID string
	Number           string
}

// propagateOrderAmendmentMessagePriceOverrideLifecycle passes records to acme.pricing.v1.PriceOverrideLifecycleService.
type propagateOrderAmendmentMessagePriceOverrideLifecycle struct {
	client pricingv1.PriceOverrideLifecycleServiceClient
}

func (s propagateOrderAmendmentMessagePriceOverrideLifecycle) Deliver(ctx context.Context, rec propagateOrderAmendmentMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SchedulePriceOverrideExpiry, &pricingv1.SchedulePriceOverrideExpiryRequest{PriceOverride: &pricingv1.PriceOverride{Description: rec.Message}, Details: &pricingv1.SchedulePriceOverrideExpiryRequest_Details{Step: rec.OrderAmendmentID}})
	return err
}

// propagateOrderAmendmentMessagePackingSlipQuery writes records to acme.fulfillment.v1.PackingSlipQueryService.
type propagateOrderAmendmentMessagePackingSlipQuery struct {
	client fulfillmentv1.PackingSlipQueryServiceClient
}

func (s propagateOrderAmendmentMessagePackingSlipQuery) Deliver(ctx context.Context, rec propagateOrderAmendmentMessageRecord) error {
	_, err := s.client.FindPackingSlips(ctx, &fulfillmentv1.FindPackingSlipsRequest{Filter: &fulfillmentv1.FindPackingSlipsRequest_Filter{Query: rec.OrderAmendmentID, OwnerId: rec.Message}, Page: &commonv1.PageRequest{PageToken: rec.Number}})
	return err
}

// propagateOrderAmendmentMessageYardQuery sends records to acme.yards.v1.YardQueryService.
type propagateOrderAmendmentMessageYardQuery struct {
	client yardsv1.YardQueryServiceClient
}

func (s propagateOrderAmendmentMessageYardQuery) Deliver(ctx context.Context, rec propagateOrderAmendmentMessageRecord) error {
	_, err := s.client.SummarizeYards(ctx, &yardsv1.SummarizeYardsRequest{YardId: rec.OrderAmendmentID, Details: &yardsv1.SummarizeYardsRequest_Details{Format: rec.Number, Cron: rec.Message}})
	return err
}
