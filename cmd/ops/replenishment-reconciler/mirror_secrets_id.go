package main

import (
	"context"
	"fmt"

	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	onboardingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/onboarding/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorSecretsID reads acme.secrets.v1.SecretQueryService/CountSecrets and hands what it keeps to the sink of its kind.
func mirrorSecretsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := secretsv1.NewSecretQueryServiceClient(conn)
	got, err := origin.CountSecrets(ctx, &secretsv1.CountSecretsRequest{OrderBy: "current-mirror-secrets-id"})
	if err != nil {
		return fmt.Errorf("acme.secrets.v1.SecretQueryService/CountSecrets: %w", err)
	}
	record := mirrorSecretsIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
	}
	sinks := map[string]mirrorSecretsIDTarget{
		"tier-lifecycle":        mirrorSecretsIDTierLifecycle{client: loyaltyv1.NewTierLifecycleServiceClient(conn)},
		"onboarding-plan":       mirrorSecretsIDOnboardingPlan{client: onboardingv1.NewOnboardingPlanServiceClient(conn)},
		"carrier-rate-approval": mirrorSecretsIDCarrierRateApproval{client: shippingv1.NewCarrierRateApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "onboarding-plan" {
			continue
		}
		if err := sink.Write(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// mirrorSecretsIDTarget is where mirrorSecretsID hands each record.
type mirrorSecretsIDTarget interface {
	Write(ctx context.Context, rec mirrorSecretsIDRecord) error
}

// mirrorSecretsIDRecord is what mirrorSecretsID keeps of each CountSecrets response.
type mirrorSecretsIDRecord struct {
	CorrelationID string
	Message       string
}

// mirrorSecretsIDTierLifecycle writes records to acme.loyalty.v1.TierLifecycleService.
type mirrorSecretsIDTierLifecycle struct {
	client loyaltyv1.TierLifecycleServiceClient
}

func (s mirrorSecretsIDTierLifecycle) Write(ctx context.Context, rec mirrorSecretsIDRecord) error {
	_, err := s.client.ActivateTier(ctx, &loyaltyv1.ActivateTierRequest{Details: &loyaltyv1.ActivateTierRequest_Details{ReasonCode: rec.CorrelationID}, TierId: rec.Message})
	return err
}

// mirrorSecretsIDOnboardingPlan hands records to acme.onboarding.v1.OnboardingPlanService.
type mirrorSecretsIDOnboardingPlan struct {
	client onboardingv1.OnboardingPlanServiceClient
}

func (s mirrorSecretsIDOnboardingPlan) Write(ctx context.Context, rec mirrorSecretsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetOnboardingPlan, &onboardingv1.GetOnboardingPlanRequest{OnboardingPlanId: rec.CorrelationID})
	return err
}

// mirrorSecretsIDCarrierRateApproval hands records to acme.shipping.v1.CarrierRateApprovalService.
type mirrorSecretsIDCarrierRateApproval struct {
	client shippingv1.CarrierRateApprovalServiceClient
}

func (s mirrorSecretsIDCarrierRateApproval) Write(ctx context.Context, rec mirrorSecretsIDRecord) error {
	_, err := s.client.DelegateCarrierRateApproval(ctx, &shippingv1.DelegateCarrierRateApprovalRequest{Reason: rec.Message})
	return err
}
