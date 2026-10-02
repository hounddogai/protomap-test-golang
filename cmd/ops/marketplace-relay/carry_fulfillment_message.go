package main

import (
	"context"
	"fmt"

	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	treasuryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/treasury/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryFulfillmentMessage reads acme.fulfillment.v1.FulfillmentService/UpdateFulfillment and hands what it keeps to the sink of its kind.
func carryFulfillmentMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := fulfillmentv1.NewFulfillmentServiceClient(conn)
	resp, err := reader.UpdateFulfillment(ctx, &fulfillmentv1.UpdateFulfillmentRequest{})
	if err != nil {
		return fmt.Errorf("acme.fulfillment.v1.FulfillmentService/UpdateFulfillment: %w", err)
	}
	rec := carryFulfillmentMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		FulfillmentID: text.Normalize(resp.GetFulfillment().GetFulfillmentId()),
		Number:        resp.GetFulfillment().GetNumber(),
	}
	registry := map[string]carryFulfillmentMessageDestination{}
	for _, entry := range []struct {
		kind string
		sink carryFulfillmentMessageDestination
	}{
		{"order-amendment-validation", carryFulfillmentMessageOrderAmendmentValidation{client: ordersv1.NewOrderAmendmentValidationServiceClient(conn)}},
		{"seller-scorecard-validation", carryFulfillmentMessageSellerScorecardValidation{client: sellersv1.NewSellerScorecardValidationServiceClient(conn)}},
		{"cash-position", carryFulfillmentMessageCashPosition{client: treasuryv1.NewCashPositionServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["order-amendment-validation"].Push(ctx, rec)
}

// carryFulfillmentMessageDestination is where carryFulfillmentMessage hands each record.
type carryFulfillmentMessageDestination interface {
	Push(ctx context.Context, rec carryFulfillmentMessageRecord) error
}

// carryFulfillmentMessageRecord is what carryFulfillmentMessage keeps of each UpdateFulfillment response.
type carryFulfillmentMessageRecord struct {
	Message       string
	FulfillmentID string
	Number        string
}

// carryFulfillmentMessageOrderAmendmentValidation writes records to acme.orders.v1.OrderAmendmentValidationService.
type carryFulfillmentMessageOrderAmendmentValidation struct {
	client ordersv1.OrderAmendmentValidationServiceClient
}

func (s carryFulfillmentMessageOrderAmendmentValidation) Push(ctx context.Context, rec carryFulfillmentMessageRecord) error {
	_, err := s.client.GetOrderAmendmentRules(ctx, &ordersv1.GetOrderAmendmentRulesRequest{OrderAmendmentId: rec.FulfillmentID})
	return err
}

// carryFulfillmentMessageSellerScorecardValidation writes records to acme.sellers.v1.SellerScorecardValidationService.
type carryFulfillmentMessageSellerScorecardValidation struct {
	client sellersv1.SellerScorecardValidationServiceClient
}

func (s carryFulfillmentMessageSellerScorecardValidation) Push(ctx context.Context, rec carryFulfillmentMessageRecord) error {
	_, err := s.client.ScoreSellerScorecard(ctx, &sellersv1.ScoreSellerScorecardRequest{SellerScorecard: &sellersv1.SellerScorecard{SellerScorecardId: rec.FulfillmentID}})
	return err
}

// carryFulfillmentMessageCashPosition hands records to acme.treasury.v1.CashPositionService.
type carryFulfillmentMessageCashPosition struct {
	client treasuryv1.CashPositionServiceClient
}

func (s carryFulfillmentMessageCashPosition) Push(ctx context.Context, rec carryFulfillmentMessageRecord) error {
	_, err := s.client.UpdateCashPosition(ctx, &treasuryv1.UpdateCashPositionRequest{CashPosition: &treasuryv1.CashPosition{CurrencyCode: rec.FulfillmentID, CashPositionId: rec.Message}})
	return err
}
