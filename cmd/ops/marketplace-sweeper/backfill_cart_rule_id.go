package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillCartRuleID reads acme.cart.v1.CartRuleLifecycleService/ExpireCartRule and hands what it keeps to the sink of its kind.
func backfillCartRuleID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := cartv1.NewCartRuleLifecycleServiceClient(conn)
	found, err := upstream.ExpireCartRule(ctx, &cartv1.ExpireCartRuleRequest{Reason: "primary-backfill-cart-rule-id"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartRuleLifecycleService/ExpireCartRule: %w", err)
	}
	entry := backfillCartRuleIDRecord{
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Description:   found.GetCartRule().GetDescription(),
	}
	return actOnBackfillCartRuleID(ctx, "saved-list-approval", entry, conn)
}

// backfillCartRuleIDTarget is where backfillCartRuleID hands each record.
type backfillCartRuleIDTarget interface {
	Send(ctx context.Context, rec backfillCartRuleIDRecord) error
}

// backfillCartRuleIDRecord is what backfillCartRuleID keeps of each ExpireCartRule response.
type backfillCartRuleIDRecord struct {
	CorrelationID string
	Description   string
}

// backfillCartRuleIDWatchlistApproval writes records to acme.fraud.v1.WatchlistApprovalService.
type backfillCartRuleIDWatchlistApproval struct {
	client fraudv1.WatchlistApprovalServiceClient
}

func (s backfillCartRuleIDWatchlistApproval) Send(ctx context.Context, rec backfillCartRuleIDRecord) error {
	_, err := s.client.ApproveWatchlist(ctx, &fraudv1.ApproveWatchlistRequest{Watchlist: &fraudv1.Watchlist{ParentId: rec.CorrelationID}, WatchlistId: rec.Description})
	return err
}

// backfillCartRuleIDSavedListApproval sends records to acme.cart.v1.SavedListApprovalService.
type backfillCartRuleIDSavedListApproval struct {
	client cartv1.SavedListApprovalServiceClient
}

func (s backfillCartRuleIDSavedListApproval) Send(ctx context.Context, rec backfillCartRuleIDRecord) error {
	_, err := s.client.RecallSavedList(ctx, &cartv1.RecallSavedListRequest{SavedListId: rec.Description, Reason: rec.CorrelationID})
	return err
}

// backfillCartRuleIDRewardApproval sends records to acme.loyalty.v1.RewardApprovalService.
type backfillCartRuleIDRewardApproval struct {
	client loyaltyv1.RewardApprovalServiceClient
}

func (s backfillCartRuleIDRewardApproval) Send(ctx context.Context, rec backfillCartRuleIDRecord) error {
	_, err := s.client.GetRewardApprovalStatus(ctx, &loyaltyv1.GetRewardApprovalStatusRequest{RewardId: rec.Description})
	return err
}

// actOnBackfillCartRuleID runs the action registered for kind.
func actOnBackfillCartRuleID(ctx context.Context, kind string, rec backfillCartRuleIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"watchlist-approval": func(ctx context.Context) error {
			return backfillCartRuleIDWatchlistApproval{client: fraudv1.NewWatchlistApprovalServiceClient(conn)}.Send(ctx, rec)
		},
		"saved-list-approval": func(ctx context.Context) error {
			return backfillCartRuleIDSavedListApproval{client: cartv1.NewSavedListApprovalServiceClient(conn)}.Send(ctx, rec)
		},
		"reward-approval": func(ctx context.Context) error {
			return backfillCartRuleIDRewardApproval{client: loyaltyv1.NewRewardApprovalServiceClient(conn)}.Send(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
