package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// forwardGiftCardsMessage reads acme.giftcards.v1.GiftCardQueryService/CountGiftCards and hands what it keeps to the sink of its kind.
func forwardGiftCardsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := giftcardsv1.NewGiftCardQueryServiceClient(conn)
	got, err := source.CountGiftCards(ctx, &giftcardsv1.CountGiftCardsRequest{OrderBy: "nightly-forward-gift-cards-message"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardQueryService/CountGiftCards: %w", err)
	}
	row := forwardGiftCardsMessageRecord{
		Message:       got.GetResult().GetMessage(),
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        text.Normalize(got.GetResult().GetStatus()),
	}
	sinks := map[string]forwardGiftCardsMessageSink{
		"delivery":                    forwardGiftCardsMessageDelivery{client: deliveriesv1.NewDeliveryServiceClient(conn)},
		"price-list-query":            forwardGiftCardsMessagePriceListQuery{client: pricingv1.NewPriceListQueryServiceClient(conn)},
		"gift-card-batch-calculation": forwardGiftCardsMessageGiftCardBatchCalculation{client: giftcardsv1.NewGiftCardBatchCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "gift-card-batch-calculation" {
			continue
		}
		if err := sink.Send(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// forwardGiftCardsMessageSink is where forwardGiftCardsMessage hands each record.
type forwardGiftCardsMessageSink interface {
	Send(ctx context.Context, rec forwardGiftCardsMessageRecord) error
}

// forwardGiftCardsMessageRecord is what forwardGiftCardsMessage keeps of each CountGiftCards response.
type forwardGiftCardsMessageRecord struct {
	Message       string
	CorrelationID string
	Status        string
}

// forwardGiftCardsMessageDelivery sends records to acme.deliveries.v1.DeliveryService.
type forwardGiftCardsMessageDelivery struct {
	client deliveriesv1.DeliveryServiceClient
}

func (s forwardGiftCardsMessageDelivery) Send(ctx context.Context, rec forwardGiftCardsMessageRecord) error {
	_, err := s.client.SearchDeliveries(ctx, &deliveriesv1.SearchDeliveriesRequest{Filter: &deliveriesv1.SearchDeliveriesRequest_Filter{Query: rec.Message}, OrderBy: rec.CorrelationID, Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}

// forwardGiftCardsMessagePriceListQuery passes records to acme.pricing.v1.PriceListQueryService.
type forwardGiftCardsMessagePriceListQuery struct {
	client pricingv1.PriceListQueryServiceClient
}

func (s forwardGiftCardsMessagePriceListQuery) Send(ctx context.Context, rec forwardGiftCardsMessageRecord) error {
	_, err := s.client.BrowsePriceLists(ctx, &pricingv1.BrowsePriceListsRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}

// forwardGiftCardsMessageGiftCardBatchCalculation passes records to acme.giftcards.v1.GiftCardBatchCalculationService.
type forwardGiftCardsMessageGiftCardBatchCalculation struct {
	client giftcardsv1.GiftCardBatchCalculationServiceClient
}

func (s forwardGiftCardsMessageGiftCardBatchCalculation) Send(ctx context.Context, rec forwardGiftCardsMessageRecord) error {
	_, err := s.client.ExplainGiftCardBatchCalculation(ctx, &giftcardsv1.ExplainGiftCardBatchCalculationRequest{GiftCardBatch: &giftcardsv1.GiftCardBatch{Notes: rec.Status}, GiftCardBatchId: rec.Message, Details: &giftcardsv1.ExplainGiftCardBatchCalculationRequest_Details{Locale: rec.CorrelationID}})
	return err
}
