package main

import (
	"context"
	"fmt"

	bankingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/banking/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	onboardingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/onboarding/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffOnboardingPlanID reads acme.onboarding.v1.OnboardingPlanService/DeleteOnboardingPlan and hands what it keeps to the sink of its kind.
func handOffOnboardingPlanID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := onboardingv1.NewOnboardingPlanServiceClient(conn)
	got, err := upstream.DeleteOnboardingPlan(ctx, &onboardingv1.DeleteOnboardingPlanRequest{Etag: "default-hand-off-onboarding-plan-id"})
	if err != nil {
		return fmt.Errorf("acme.onboarding.v1.OnboardingPlanService/DeleteOnboardingPlan: %w", err)
	}
	entry := handOffOnboardingPlanIDRecord{
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Status:        got.GetResult().GetStatus(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
	}
	return actOnHandOffOnboardingPlanID(ctx, "bank-account", entry, conn)
}

// handOffOnboardingPlanIDSink is where handOffOnboardingPlanID hands each record.
type handOffOnboardingPlanIDSink interface {
	Forward(ctx context.Context, rec handOffOnboardingPlanIDRecord) error
}

// handOffOnboardingPlanIDRecord is what handOffOnboardingPlanID keeps of each DeleteOnboardingPlan response.
type handOffOnboardingPlanIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// handOffOnboardingPlanIDJobOpeningCalculation passes records to acme.recruiting.v1.JobOpeningCalculationService.
type handOffOnboardingPlanIDJobOpeningCalculation struct {
	client recruitingv1.JobOpeningCalculationServiceClient
}

func (s handOffOnboardingPlanIDJobOpeningCalculation) Forward(ctx context.Context, rec handOffOnboardingPlanIDRecord) error {
	_, err := s.client.CalculateJobOpening(ctx, &recruitingv1.CalculateJobOpeningRequest{JobOpeningId: rec.Message, Reason: rec.Status})
	return err
}

// handOffOnboardingPlanIDBankAccount hands records to acme.banking.v1.BankAccountService.
type handOffOnboardingPlanIDBankAccount struct {
	client bankingv1.BankAccountServiceClient
}

func (s handOffOnboardingPlanIDBankAccount) Forward(ctx context.Context, rec handOffOnboardingPlanIDRecord) error {
	_, err := s.client.CloneBankAccount(ctx, &bankingv1.CloneBankAccountRequest{BankAccount: &bankingv1.BankAccount{BankAccountId: rec.CorrelationID}})
	return err
}

// handOffOnboardingPlanIDWatchlistLifecycle sends records to acme.fraud.v1.WatchlistLifecycleService.
type handOffOnboardingPlanIDWatchlistLifecycle struct {
	client fraudv1.WatchlistLifecycleServiceClient
}

func (s handOffOnboardingPlanIDWatchlistLifecycle) Forward(ctx context.Context, rec handOffOnboardingPlanIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReinstateWatchlist, &fraudv1.ReinstateWatchlistRequest{Reason: rec.CorrelationID, WatchlistId: rec.Status})
	return err
}

// actOnHandOffOnboardingPlanID runs the action registered for kind.
func actOnHandOffOnboardingPlanID(ctx context.Context, kind string, rec handOffOnboardingPlanIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"job-opening-calculation": func(ctx context.Context) error {
			return handOffOnboardingPlanIDJobOpeningCalculation{client: recruitingv1.NewJobOpeningCalculationServiceClient(conn)}.Forward(ctx, rec)
		},
		"bank-account": func(ctx context.Context) error {
			return handOffOnboardingPlanIDBankAccount{client: bankingv1.NewBankAccountServiceClient(conn)}.Forward(ctx, rec)
		},
		"watchlist-lifecycle": func(ctx context.Context) error {
			return handOffOnboardingPlanIDWatchlistLifecycle{client: fraudv1.NewWatchlistLifecycleServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
