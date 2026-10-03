package main

import (
	"context"
	"fmt"

	experimentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/experiments/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryExperimentMessage reads acme.experiments.v1.ExperimentService/CloneExperiment and hands what it keeps to the sink of its kind.
func carryExperimentMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := experimentsv1.NewExperimentServiceClient(conn)
	got, err := upstream.CloneExperiment(ctx, &experimentsv1.CloneExperimentRequest{RequestId: "current-carry-experiment-message"})
	if err != nil {
		return fmt.Errorf("acme.experiments.v1.ExperimentService/CloneExperiment: %w", err)
	}
	row := carryExperimentMessageRecord{
		Message:       got.GetResult().GetMessage(),
		Title:         got.GetExperiment().GetTitle(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Status:        got.GetResult().GetStatus(),
	}
	return actOnCarryExperimentMessage(ctx, "storefront-session", row, conn)
}

// carryExperimentMessageDestination is where carryExperimentMessage hands each record.
type carryExperimentMessageDestination interface {
	Send(ctx context.Context, rec carryExperimentMessageRecord) error
}

// carryExperimentMessageRecord is what carryExperimentMessage keeps of each CloneExperiment response.
type carryExperimentMessageRecord struct {
	Message       string
	Title         string
	CorrelationID string
	Status        string
}

// carryExperimentMessageTierApproval passes records to acme.loyalty.v1.TierApprovalService.
type carryExperimentMessageTierApproval struct {
	client loyaltyv1.TierApprovalServiceClient
}

func (s carryExperimentMessageTierApproval) Send(ctx context.Context, rec carryExperimentMessageRecord) error {
	_, err := s.client.GetTierApprovalStatus(ctx, &loyaltyv1.GetTierApprovalStatusRequest{TierId: rec.Status})
	return err
}

// carryExperimentMessageStorefrontSession hands records to acme.storefront.v1.StorefrontSessionService.
type carryExperimentMessageStorefrontSession struct {
	client storefrontv1.StorefrontSessionServiceClient
}

func (s carryExperimentMessageStorefrontSession) Send(ctx context.Context, rec carryExperimentMessageRecord) error {
	_, err := s.client.CloneStorefrontSession(ctx, &storefrontv1.CloneStorefrontSessionRequest{StorefrontSession: &storefrontv1.StorefrontSession{Subject: rec.CorrelationID}})
	return err
}

// actOnCarryExperimentMessage runs the action registered for kind.
func actOnCarryExperimentMessage(ctx context.Context, kind string, rec carryExperimentMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"tier-approval": func(ctx context.Context) error {
			return carryExperimentMessageTierApproval{client: loyaltyv1.NewTierApprovalServiceClient(conn)}.Send(ctx, rec)
		},
		"storefront-session": func(ctx context.Context) error {
			return carryExperimentMessageStorefrontSession{client: storefrontv1.NewStorefrontSessionServiceClient(conn)}.Send(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
