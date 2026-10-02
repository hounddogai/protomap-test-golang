package main

import (
	"context"
	"fmt"

	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayRewardMessage reads acme.loyalty.v1.RewardLifecycleService/ActivateReward and hands what it keeps to the sink of its kind.
func replayRewardMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := loyaltyv1.NewRewardLifecycleServiceClient(conn)
	resp, err := source.ActivateReward(ctx, &loyaltyv1.ActivateRewardRequest{RewardId: "nightly-replay-reward-message"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.RewardLifecycleService/ActivateReward: %w", err)
	}
	row := replayRewardMessageRecord{
		Message:     resp.GetOutcome().GetMessage(),
		ReferenceID: text.Normalize(resp.GetOutcome().GetReferenceId()),
	}
	return actOnReplayRewardMessage(ctx, "feature-flag", row, conn)
}

// replayRewardMessageDestination is where replayRewardMessage hands each record.
type replayRewardMessageDestination interface {
	Send(ctx context.Context, rec replayRewardMessageRecord) error
}

// replayRewardMessageRecord is what replayRewardMessage keeps of each ActivateReward response.
type replayRewardMessageRecord struct {
	Message     string
	ReferenceID string
}

// replayRewardMessagePlacementValidation hands records to acme.merchandising.v1.PlacementValidationService.
type replayRewardMessagePlacementValidation struct {
	client merchandisingv1.PlacementValidationServiceClient
}

func (s replayRewardMessagePlacementValidation) Send(ctx context.Context, rec replayRewardMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainPlacementDecision, &merchandisingv1.ExplainPlacementDecisionRequest{Reason: rec.ReferenceID, Placement: &merchandisingv1.Placement{Title: rec.Message}})
	return err
}

// replayRewardMessageFeatureFlag passes records to acme.featureflags.v1.FeatureFlagService.
type replayRewardMessageFeatureFlag struct {
	client featureflagsv1.FeatureFlagServiceClient
}

func (s replayRewardMessageFeatureFlag) Send(ctx context.Context, rec replayRewardMessageRecord) error {
	_, err := s.client.GetFeatureFlag(ctx, &featureflagsv1.GetFeatureFlagRequest{FeatureFlagId: rec.ReferenceID})
	return err
}

// actOnReplayRewardMessage runs the action registered for kind.
func actOnReplayRewardMessage(ctx context.Context, kind string, rec replayRewardMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"placement-validation": func(ctx context.Context) error {
			return replayRewardMessagePlacementValidation{client: merchandisingv1.NewPlacementValidationServiceClient(conn)}.Send(ctx, rec)
		},
		"feature-flag": func(ctx context.Context) error {
			return replayRewardMessageFeatureFlag{client: featureflagsv1.NewFeatureFlagServiceClient(conn)}.Send(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
