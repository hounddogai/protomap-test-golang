package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	recommendationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recommendations/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// forwardShippingQuotesID reads acme.checkout.v1.ShippingQuoteQueryService/FindShippingQuotes and hands what it keeps to the sink of its kind.
func forwardShippingQuotesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := checkoutv1.NewShippingQuoteQueryServiceClient(conn)
	reply, err := source.FindShippingQuotes(ctx, &checkoutv1.FindShippingQuotesRequest{OrderBy: "live-forward-shipping-quotes-id"})
	if err != nil {
		return fmt.Errorf("acme.checkout.v1.ShippingQuoteQueryService/FindShippingQuotes: %w", err)
	}
	row := forwardShippingQuotesIDRecord{
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
		Status:        text.Normalize(reply.GetResult().GetStatus()),
	}
	registry := map[string]forwardShippingQuotesIDSink{}
	for _, entry := range []struct {
		kind string
		sink forwardShippingQuotesIDSink
	}{
		{"gift-card-batch-workflow", forwardShippingQuotesIDGiftCardBatchWorkflow{client: giftcardsv1.NewGiftCardBatchWorkflowServiceClient(conn)}},
		{"promotion-workflow", forwardShippingQuotesIDPromotionWorkflow{client: promotionsv1.NewPromotionWorkflowServiceClient(conn)}},
		{"recommendation-set-query", forwardShippingQuotesIDRecommendationSetQuery{client: recommendationsv1.NewRecommendationSetQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["gift-card-batch-workflow"].Deliver(ctx, row)
}

// forwardShippingQuotesIDSink is where forwardShippingQuotesID hands each record.
type forwardShippingQuotesIDSink interface {
	Deliver(ctx context.Context, rec forwardShippingQuotesIDRecord) error
}

// forwardShippingQuotesIDRecord is what forwardShippingQuotesID keeps of each FindShippingQuotes response.
type forwardShippingQuotesIDRecord struct {
	CorrelationID string
	Status        string
}

// forwardShippingQuotesIDGiftCardBatchWorkflow hands records to acme.giftcards.v1.GiftCardBatchWorkflowService.
type forwardShippingQuotesIDGiftCardBatchWorkflow struct {
	client giftcardsv1.GiftCardBatchWorkflowServiceClient
}

func (s forwardShippingQuotesIDGiftCardBatchWorkflow) Deliver(ctx context.Context, rec forwardShippingQuotesIDRecord) error {
	_, err := s.client.CancelGiftCardBatchWorkflow(ctx, &giftcardsv1.CancelGiftCardBatchWorkflowRequest{GiftCardBatchId: rec.CorrelationID})
	return err
}

// forwardShippingQuotesIDPromotionWorkflow writes records to acme.promotions.v1.PromotionWorkflowService.
type forwardShippingQuotesIDPromotionWorkflow struct {
	client promotionsv1.PromotionWorkflowServiceClient
}

func (s forwardShippingQuotesIDPromotionWorkflow) Deliver(ctx context.Context, rec forwardShippingQuotesIDRecord) error {
	_, err := s.client.AdvancePromotionWorkflow(ctx, &promotionsv1.AdvancePromotionWorkflowRequest{Details: &promotionsv1.AdvancePromotionWorkflowRequest_Details{InitiatedBy: rec.CorrelationID}, Reason: rec.Status})
	return err
}

// forwardShippingQuotesIDRecommendationSetQuery sends records to acme.recommendations.v1.RecommendationSetQueryService.
type forwardShippingQuotesIDRecommendationSetQuery struct {
	client recommendationsv1.RecommendationSetQueryServiceClient
}

func (s forwardShippingQuotesIDRecommendationSetQuery) Deliver(ctx context.Context, rec forwardShippingQuotesIDRecord) error {
	_, err := s.client.PeekRecommendationSet(ctx, &recommendationsv1.PeekRecommendationSetRequest{RecommendationSetId: rec.CorrelationID})
	return err
}
