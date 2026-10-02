package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carrySubscriptionPlanWorkflowName reads acme.subscriptions.v1.SubscriptionPlanWorkflowService/AdvanceSubscriptionPlanWorkflow and hands what it keeps to the sink of its kind.
func carrySubscriptionPlanWorkflowName(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := subscriptionsv1.NewSubscriptionPlanWorkflowServiceClient(conn)
	reply, err := upstream.AdvanceSubscriptionPlanWorkflow(ctx, &subscriptionsv1.AdvanceSubscriptionPlanWorkflowRequest{SubscriptionPlanId: "nightly-carry-subscription-plan-workflow-name"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.SubscriptionPlanWorkflowService/AdvanceSubscriptionPlanWorkflow: %w", err)
	}
	row := carrySubscriptionPlanWorkflowNameRecord{
		Name:               text.Normalize(reply.GetSubscriptionPlan().GetName()),
		Message:            reply.GetResult().GetMessage(),
		SubscriptionPlanID: reply.GetSubscriptionPlan().GetSubscriptionPlanId(),
		Description:        reply.GetSubscriptionPlan().GetDescription(),
	}
	return dispatchCarrySubscriptionPlanWorkflowName(ctx, "reward-lifecycle", row, conn)
}

// carrySubscriptionPlanWorkflowNameTarget is where carrySubscriptionPlanWorkflowName hands each record.
type carrySubscriptionPlanWorkflowNameTarget interface {
	Write(ctx context.Context, rec carrySubscriptionPlanWorkflowNameRecord) error
}

// carrySubscriptionPlanWorkflowNameRecord is what carrySubscriptionPlanWorkflowName keeps of each AdvanceSubscriptionPlanWorkflow response.
type carrySubscriptionPlanWorkflowNameRecord struct {
	Name               string
	Message            string
	SubscriptionPlanID string
	Description        string
}

// carrySubscriptionPlanWorkflowNameSellerListingQuery hands records to acme.sellers.v1.SellerListingQueryService.
type carrySubscriptionPlanWorkflowNameSellerListingQuery struct {
	client sellersv1.SellerListingQueryServiceClient
}

func (s carrySubscriptionPlanWorkflowNameSellerListingQuery) Write(ctx context.Context, rec carrySubscriptionPlanWorkflowNameRecord) error {
	_, err := s.client.BrowseSellerListings(ctx, &sellersv1.BrowseSellerListingsRequest{Page: &commonv1.PageRequest{PageToken: rec.Description}, Filter: &sellersv1.BrowseSellerListingsRequest_Filter{Query: rec.SubscriptionPlanID}})
	return err
}

// carrySubscriptionPlanWorkflowNameRewardLifecycle hands records to acme.loyalty.v1.RewardLifecycleService.
type carrySubscriptionPlanWorkflowNameRewardLifecycle struct {
	client loyaltyv1.RewardLifecycleServiceClient
}

func (s carrySubscriptionPlanWorkflowNameRewardLifecycle) Write(ctx context.Context, rec carrySubscriptionPlanWorkflowNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReinstateReward, &loyaltyv1.ReinstateRewardRequest{Reason: rec.Name, Details: &loyaltyv1.ReinstateRewardRequest_Details{ReasonCode: rec.Description}, RewardId: rec.SubscriptionPlanID})
	return err
}

// carrySubscriptionPlanWorkflowNameLogOnly only logs, for kinds no service takes yet.
type carrySubscriptionPlanWorkflowNameLogOnly struct{}

func (carrySubscriptionPlanWorkflowNameLogOnly) Write(ctx context.Context, rec carrySubscriptionPlanWorkflowNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// dispatchCarrySubscriptionPlanWorkflowName picks the writer of a kind and runs it.
func dispatchCarrySubscriptionPlanWorkflowName(ctx context.Context, kind string, rec carrySubscriptionPlanWorkflowNameRecord, conn grpc.ClientConnInterface) error {
	write := carrySubscriptionPlanWorkflowNameLogOnly{}.Write
	switch kind {
	case "seller-listing-query":
		write = carrySubscriptionPlanWorkflowNameSellerListingQuery{client: sellersv1.NewSellerListingQueryServiceClient(conn)}.Write
	case "reward-lifecycle":
		write = carrySubscriptionPlanWorkflowNameRewardLifecycle{client: loyaltyv1.NewRewardLifecycleServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
