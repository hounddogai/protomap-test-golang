package main

import (
	"context"
	"fmt"

	financeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/financeportal/v1"
	payrollv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payroll/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushCurrencyRatesCode reads acme.pricing.v1.CurrencyRateCalculationService/RecalculateCurrencyRates and hands what it keeps to the sink of its kind.
func pushCurrencyRatesCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := pricingv1.NewCurrencyRateCalculationServiceClient(conn)
	got, err := source.RecalculateCurrencyRates(ctx, &pricingv1.RecalculateCurrencyRatesRequest{CurrencyRateId: "nightly-push-currency-rates-code"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.CurrencyRateCalculationService/RecalculateCurrencyRates: %w", err)
	}
	entry := pushCurrencyRatesCodeRecord{
		CurrencyCode: got.GetBreakdown().GetCurrencyCode(),
		Kind:         text.Normalize(got.GetCurrencyRate().GetKind()),
		Source:       text.Normalize(got.GetCurrencyRate().GetSource()),
	}
	return actOnPushCurrencyRatesCode(ctx, "restock-decision-reporting", entry, conn)
}

// pushCurrencyRatesCodeWriter is where pushCurrencyRatesCode hands each record.
type pushCurrencyRatesCodeWriter interface {
	Apply(ctx context.Context, rec pushCurrencyRatesCodeRecord) error
}

// pushCurrencyRatesCodeRecord is what pushCurrencyRatesCode keeps of each RecalculateCurrencyRates response.
type pushCurrencyRatesCodeRecord struct {
	CurrencyCode string
	Kind         string
	Source       string
}

// pushCurrencyRatesCodePayRunQuery writes records to acme.payroll.v1.PayRunQueryService.
type pushCurrencyRatesCodePayRunQuery struct {
	client payrollv1.PayRunQueryServiceClient
}

func (s pushCurrencyRatesCodePayRunQuery) Apply(ctx context.Context, rec pushCurrencyRatesCodeRecord) error {
	_, err := s.client.SummarizePayRuns(ctx, &payrollv1.SummarizePayRunsRequest{Reason: rec.Source})
	return err
}

// pushCurrencyRatesCodeFinanceWorkspaceQuery passes records to acme.financeportal.v1.FinanceWorkspaceQueryService.
type pushCurrencyRatesCodeFinanceWorkspaceQuery struct {
	client financeportalv1.FinanceWorkspaceQueryServiceClient
}

func (s pushCurrencyRatesCodeFinanceWorkspaceQuery) Apply(ctx context.Context, rec pushCurrencyRatesCodeRecord) error {
	_, err := s.client.LookupFinanceWorkspace(ctx, &financeportalv1.LookupFinanceWorkspaceRequest{FinanceWorkspaceId: rec.CurrencyCode})
	return err
}

// pushCurrencyRatesCodeRestockDecisionReporting writes records to acme.returns.v1.RestockDecisionReportingService.
type pushCurrencyRatesCodeRestockDecisionReporting struct {
	client returnsv1.RestockDecisionReportingServiceClient
}

func (s pushCurrencyRatesCodeRestockDecisionReporting) Apply(ctx context.Context, rec pushCurrencyRatesCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.FetchRestockDecisionReport, &returnsv1.FetchRestockDecisionReportRequest{RestockDecisionId: rec.Source})
	return err
}

// actOnPushCurrencyRatesCode runs the action registered for kind.
func actOnPushCurrencyRatesCode(ctx context.Context, kind string, rec pushCurrencyRatesCodeRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"pay-run-query": func(ctx context.Context) error {
			return pushCurrencyRatesCodePayRunQuery{client: payrollv1.NewPayRunQueryServiceClient(conn)}.Apply(ctx, rec)
		},
		"finance-workspace-query": func(ctx context.Context) error {
			return pushCurrencyRatesCodeFinanceWorkspaceQuery{client: financeportalv1.NewFinanceWorkspaceQueryServiceClient(conn)}.Apply(ctx, rec)
		},
		"restock-decision-reporting": func(ctx context.Context) error {
			return pushCurrencyRatesCodeRestockDecisionReporting{client: returnsv1.NewRestockDecisionReportingServiceClient(conn)}.Apply(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
