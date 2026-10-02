package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayTierLifecycleMessage reads acme.loyalty.v1.TierLifecycleService/GetTierLifecycle and hands what it keeps to the sink of its kind.
func replayTierLifecycleMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := loyaltyv1.NewTierLifecycleServiceClient(conn)
	reply, err := origin.GetTierLifecycle(ctx, &loyaltyv1.GetTierLifecycleRequest{TierId: "default-replay-tier-lifecycle-message"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.TierLifecycleService/GetTierLifecycle: %w", err)
	}
	entry := replayTierLifecycleMessageRecord{
		Message: reply.GetResult().GetMessage(),
		Status:  reply.GetResult().GetStatus(),
		Name:    reply.GetTier().GetName(),
	}
	return actOnReplayTierLifecycleMessage(ctx, "seller-payout-schedule-validation", entry, conn)
}

// replayTierLifecycleMessageSink is where replayTierLifecycleMessage hands each record.
type replayTierLifecycleMessageSink interface {
	Push(ctx context.Context, rec replayTierLifecycleMessageRecord) error
}

// replayTierLifecycleMessageRecord is what replayTierLifecycleMessage keeps of each GetTierLifecycle response.
type replayTierLifecycleMessageRecord struct {
	Message string
	Status  string
	Name    string
}

// replayTierLifecycleMessagePriceQuoteCalculation writes records to acme.pricing.v1.PriceQuoteCalculationService.
type replayTierLifecycleMessagePriceQuoteCalculation struct {
	client pricingv1.PriceQuoteCalculationServiceClient
}

func (s replayTierLifecycleMessagePriceQuoteCalculation) Push(ctx context.Context, rec replayTierLifecycleMessageRecord) error {
	_, err := s.client.RecalculatePriceQuotes(ctx, &pricingv1.RecalculatePriceQuotesRequest{PriceQuote: &pricingv1.PriceQuote{PriceQuoteId: rec.Message}})
	return err
}

// replayTierLifecycleMessageLoyaltyMemberWorkflow writes records to acme.loyalty.v1.LoyaltyMemberWorkflowService.
type replayTierLifecycleMessageLoyaltyMemberWorkflow struct {
	client loyaltyv1.LoyaltyMemberWorkflowServiceClient
}

func (s replayTierLifecycleMessageLoyaltyMemberWorkflow) Push(ctx context.Context, rec replayTierLifecycleMessageRecord) error {
	_, err := s.client.CancelLoyaltyMemberWorkflow(ctx, &loyaltyv1.CancelLoyaltyMemberWorkflowRequest{Reason: rec.Message, Details: &loyaltyv1.CancelLoyaltyMemberWorkflowRequest_Details{InitiatedBy: rec.Name}, LoyaltyMember: &loyaltyv1.LoyaltyMember{CurrencyCode: rec.Status}})
	return err
}

// replayTierLifecycleMessageSavedListQuery hands records to acme.cart.v1.SavedListQueryService.
type replayTierLifecycleMessageSavedListQuery struct {
	client cartv1.SavedListQueryServiceClient
}

func (s replayTierLifecycleMessageSavedListQuery) Push(ctx context.Context, rec replayTierLifecycleMessageRecord) error {
	_, err := s.client.LookupSavedList(ctx, &cartv1.LookupSavedListRequest{SavedListId: rec.Message})
	return err
}

// replayTierLifecycleMessageSellerPayoutScheduleValidation passes records to acme.sellers.v1.SellerPayoutScheduleValidationService.
type replayTierLifecycleMessageSellerPayoutScheduleValidation struct {
	client sellersv1.SellerPayoutScheduleValidationServiceClient
}

func (s replayTierLifecycleMessageSellerPayoutScheduleValidation) Push(ctx context.Context, rec replayTierLifecycleMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainSellerPayoutScheduleDecision, &sellersv1.ExplainSellerPayoutScheduleDecisionRequest{SellerPayoutSchedule: &sellersv1.SellerPayoutSchedule{SellerPayoutScheduleId: rec.Status}})
	return err
}

// actOnReplayTierLifecycleMessage runs the action registered for kind.
func actOnReplayTierLifecycleMessage(ctx context.Context, kind string, rec replayTierLifecycleMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"price-quote-calculation": func(ctx context.Context) error {
			return replayTierLifecycleMessagePriceQuoteCalculation{client: pricingv1.NewPriceQuoteCalculationServiceClient(conn)}.Push(ctx, rec)
		},
		"loyalty-member-workflow": func(ctx context.Context) error {
			return replayTierLifecycleMessageLoyaltyMemberWorkflow{client: loyaltyv1.NewLoyaltyMemberWorkflowServiceClient(conn)}.Push(ctx, rec)
		},
		"saved-list-query": func(ctx context.Context) error {
			return replayTierLifecycleMessageSavedListQuery{client: cartv1.NewSavedListQueryServiceClient(conn)}.Push(ctx, rec)
		},
		"seller-payout-schedule-validation": func(ctx context.Context) error {
			return replayTierLifecycleMessageSellerPayoutScheduleValidation{client: sellersv1.NewSellerPayoutScheduleValidationServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
