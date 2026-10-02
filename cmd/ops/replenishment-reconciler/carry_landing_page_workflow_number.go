package main

import (
	"context"
	"fmt"

	benefitsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/benefits/v1"
	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	treasuryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/treasury/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryLandingPageWorkflowNumber reads acme.storefront.v1.LandingPageWorkflowService/SignalLandingPageWorkflow and hands what it keeps to the sink of its kind.
func carryLandingPageWorkflowNumber(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := storefrontv1.NewLandingPageWorkflowServiceClient(conn)
	found, err := reader.SignalLandingPageWorkflow(ctx, &storefrontv1.SignalLandingPageWorkflowRequest{LandingPageId: "nightly-carry-landing-page-workflow-number"})
	if err != nil {
		return fmt.Errorf("acme.storefront.v1.LandingPageWorkflowService/SignalLandingPageWorkflow: %w", err)
	}
	rec := carryLandingPageWorkflowNumberRecord{
		Number: found.GetLandingPage().GetNumber(),
		Status: text.Normalize(found.GetResult().GetStatus()),
	}
	sinks := map[string]carryLandingPageWorkflowNumberDestination{
		"benefit-plan":              carryLandingPageWorkflowNumberBenefitPlan{client: benefitsv1.NewBenefitPlanServiceClient(conn)},
		"carrier-rate-validation":   carryLandingPageWorkflowNumberCarrierRateValidation{client: shippingv1.NewCarrierRateValidationServiceClient(conn)},
		"cash-position-calculation": carryLandingPageWorkflowNumberCashPositionCalculation{client: treasuryv1.NewCashPositionCalculationServiceClient(conn)},
		"cart-rule-approval":        carryLandingPageWorkflowNumberCartRuleApproval{client: cartv1.NewCartRuleApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "benefit-plan" {
			continue
		}
		if err := sink.Write(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// carryLandingPageWorkflowNumberDestination is where carryLandingPageWorkflowNumber hands each record.
type carryLandingPageWorkflowNumberDestination interface {
	Write(ctx context.Context, rec carryLandingPageWorkflowNumberRecord) error
}

// carryLandingPageWorkflowNumberRecord is what carryLandingPageWorkflowNumber keeps of each SignalLandingPageWorkflow response.
type carryLandingPageWorkflowNumberRecord struct {
	Number string
	Status string
}

// carryLandingPageWorkflowNumberBenefitPlan passes records to acme.benefits.v1.BenefitPlanService.
type carryLandingPageWorkflowNumberBenefitPlan struct {
	client benefitsv1.BenefitPlanServiceClient
}

func (s carryLandingPageWorkflowNumberBenefitPlan) Write(ctx context.Context, rec carryLandingPageWorkflowNumberRecord) error {
	_, err := s.client.CreateBenefitPlan(ctx, &benefitsv1.CreateBenefitPlanRequest{RequestId: rec.Number})
	return err
}

// carryLandingPageWorkflowNumberCarrierRateValidation sends records to acme.shipping.v1.CarrierRateValidationService.
type carryLandingPageWorkflowNumberCarrierRateValidation struct {
	client shippingv1.CarrierRateValidationServiceClient
}

func (s carryLandingPageWorkflowNumberCarrierRateValidation) Write(ctx context.Context, rec carryLandingPageWorkflowNumberRecord) error {
	_, err := s.client.ScoreCarrierRate(ctx, &shippingv1.ScoreCarrierRateRequest{CarrierRate: &shippingv1.CarrierRate{Name: rec.Status}})
	return err
}

// carryLandingPageWorkflowNumberCashPositionCalculation hands records to acme.treasury.v1.CashPositionCalculationService.
type carryLandingPageWorkflowNumberCashPositionCalculation struct {
	client treasuryv1.CashPositionCalculationServiceClient
}

func (s carryLandingPageWorkflowNumberCashPositionCalculation) Write(ctx context.Context, rec carryLandingPageWorkflowNumberRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainCashPositionCalculation, &treasuryv1.ExplainCashPositionCalculationRequest{Reason: rec.Number})
	return err
}

// carryLandingPageWorkflowNumberCartRuleApproval hands records to acme.cart.v1.CartRuleApprovalService.
type carryLandingPageWorkflowNumberCartRuleApproval struct {
	client cartv1.CartRuleApprovalServiceClient
}

func (s carryLandingPageWorkflowNumberCartRuleApproval) Write(ctx context.Context, rec carryLandingPageWorkflowNumberRecord) error {
	_, err := grpcx.Call(ctx, s.client.RejectCartRule, &cartv1.RejectCartRuleRequest{Reason: rec.Status})
	return err
}
