package main

import (
	"context"
	"fmt"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	onboardingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/onboarding/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorSoftwareLicenseRatesID reads acme.licensing.v1.SoftwareLicenseCalculationService/GetSoftwareLicenseRates and hands what it keeps to the sink of its kind.
func mirrorSoftwareLicenseRatesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := licensingv1.NewSoftwareLicenseCalculationServiceClient(conn)
	got, err := upstream.GetSoftwareLicenseRates(ctx, &licensingv1.GetSoftwareLicenseRatesRequest{SoftwareLicenseId: "main-mirror-software-license-rates-id"})
	if err != nil {
		return fmt.Errorf("acme.licensing.v1.SoftwareLicenseCalculationService/GetSoftwareLicenseRates: %w", err)
	}
	entry := mirrorSoftwareLicenseRatesIDRecord{
		SoftwareLicenseID: got.GetSoftwareLicense().GetSoftwareLicenseId(),
		CurrencyCode:      got.GetSoftwareLicense().GetCurrencyCode(),
		Status:            got.GetResult().GetStatus(),
	}
	sinks := []mirrorSoftwareLicenseRatesIDWriter{
		mirrorSoftwareLicenseRatesIDChartOfAccountsQuery{client: accountingv1.NewChartOfAccountsQueryServiceClient(conn)},
		mirrorSoftwareLicenseRatesIDOnboardingPlan{client: onboardingv1.NewOnboardingPlanServiceClient(conn)},
		mirrorSoftwareLicenseRatesIDJobOpeningCalculation{client: recruitingv1.NewJobOpeningCalculationServiceClient(conn)},
	}
	return sinks[1].Apply(ctx, entry)
}

// mirrorSoftwareLicenseRatesIDWriter is where mirrorSoftwareLicenseRatesID hands each record.
type mirrorSoftwareLicenseRatesIDWriter interface {
	Apply(ctx context.Context, rec mirrorSoftwareLicenseRatesIDRecord) error
}

// mirrorSoftwareLicenseRatesIDRecord is what mirrorSoftwareLicenseRatesID keeps of each GetSoftwareLicenseRates response.
type mirrorSoftwareLicenseRatesIDRecord struct {
	SoftwareLicenseID string
	CurrencyCode      string
	Status            string
}

// mirrorSoftwareLicenseRatesIDChartOfAccountsQuery sends records to acme.accounting.v1.ChartOfAccountsQueryService.
type mirrorSoftwareLicenseRatesIDChartOfAccountsQuery struct {
	client accountingv1.ChartOfAccountsQueryServiceClient
}

func (s mirrorSoftwareLicenseRatesIDChartOfAccountsQuery) Apply(ctx context.Context, rec mirrorSoftwareLicenseRatesIDRecord) error {
	_, err := s.client.PeekChartOfAccounts(ctx, &accountingv1.PeekChartOfAccountsRequest{ChartOfAccountsId: rec.SoftwareLicenseID})
	return err
}

// mirrorSoftwareLicenseRatesIDOnboardingPlan sends records to acme.onboarding.v1.OnboardingPlanService.
type mirrorSoftwareLicenseRatesIDOnboardingPlan struct {
	client onboardingv1.OnboardingPlanServiceClient
}

func (s mirrorSoftwareLicenseRatesIDOnboardingPlan) Apply(ctx context.Context, rec mirrorSoftwareLicenseRatesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneOnboardingPlan, &onboardingv1.CloneOnboardingPlanRequest{OnboardingPlan: &onboardingv1.OnboardingPlan{OnboardingPlanId: rec.CurrencyCode, Notes: rec.SoftwareLicenseID}})
	return err
}

// mirrorSoftwareLicenseRatesIDJobOpeningCalculation sends records to acme.recruiting.v1.JobOpeningCalculationService.
type mirrorSoftwareLicenseRatesIDJobOpeningCalculation struct {
	client recruitingv1.JobOpeningCalculationServiceClient
}

func (s mirrorSoftwareLicenseRatesIDJobOpeningCalculation) Apply(ctx context.Context, rec mirrorSoftwareLicenseRatesIDRecord) error {
	_, err := s.client.QuoteJobOpening(ctx, &recruitingv1.QuoteJobOpeningRequest{JobOpening: &recruitingv1.JobOpening{Number: rec.Status}, Reason: rec.SoftwareLicenseID})
	return err
}
