package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	yardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/yards/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleYardID reads acme.yards.v1.YardService/DeleteYard and hands what it keeps to the sink of its kind.
func settleYardID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := yardsv1.NewYardServiceClient(conn)
	resp, err := origin.DeleteYard(ctx, &yardsv1.DeleteYardRequest{Reason: "main-settle-yard-id"})
	if err != nil {
		return fmt.Errorf("acme.yards.v1.YardService/DeleteYard: %w", err)
	}
	row := settleYardIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Message:       resp.GetResult().GetMessage(),
		Status:        resp.GetResult().GetStatus(),
	}
	registry := map[string]settleYardIDTarget{}
	for _, entry := range []struct {
		kind string
		sink settleYardIDTarget
	}{
		{"partner-order-workflow", settleYardIDPartnerOrderWorkflow{client: partnerapiv1.NewPartnerOrderWorkflowServiceClient(conn)}},
		{"price-list-query", settleYardIDPriceListQuery{client: pricingv1.NewPriceListQueryServiceClient(conn)}},
		{"gift-card-batch-query", settleYardIDGiftCardBatchQuery{client: giftcardsv1.NewGiftCardBatchQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["price-list-query"].Deliver(ctx, row)
}

// settleYardIDTarget is where settleYardID hands each record.
type settleYardIDTarget interface {
	Deliver(ctx context.Context, rec settleYardIDRecord) error
}

// settleYardIDRecord is what settleYardID keeps of each DeleteYard response.
type settleYardIDRecord struct {
	CorrelationID string
	Message       string
	Status        string
}

// settleYardIDPartnerOrderWorkflow passes records to acme.partnerapi.v1.PartnerOrderWorkflowService.
type settleYardIDPartnerOrderWorkflow struct {
	client partnerapiv1.PartnerOrderWorkflowServiceClient
}

func (s settleYardIDPartnerOrderWorkflow) Deliver(ctx context.Context, rec settleYardIDRecord) error {
	_, err := s.client.AdvancePartnerOrderWorkflow(ctx, &partnerapiv1.AdvancePartnerOrderWorkflowRequest{PartnerOrder: &partnerapiv1.PartnerOrder{PartnerOrderId: rec.Status}})
	return err
}

// settleYardIDPriceListQuery passes records to acme.pricing.v1.PriceListQueryService.
type settleYardIDPriceListQuery struct {
	client pricingv1.PriceListQueryServiceClient
}

func (s settleYardIDPriceListQuery) Deliver(ctx context.Context, rec settleYardIDRecord) error {
	_, err := s.client.SuggestPriceLists(ctx, &pricingv1.SuggestPriceListsRequest{Filter: &pricingv1.SuggestPriceListsRequest_Filter{OwnerId: rec.Status}})
	return err
}

// settleYardIDGiftCardBatchQuery hands records to acme.giftcards.v1.GiftCardBatchQueryService.
type settleYardIDGiftCardBatchQuery struct {
	client giftcardsv1.GiftCardBatchQueryServiceClient
}

func (s settleYardIDGiftCardBatchQuery) Deliver(ctx context.Context, rec settleYardIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupGiftCardBatch, &giftcardsv1.LookupGiftCardBatchRequest{GiftCardBatchId: rec.Message})
	return err
}
