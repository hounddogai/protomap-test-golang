package main

import (
	"context"
	"fmt"
	"log/slog"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryReplenishmentPlanRulesNumber reads acme.inventory.v1.ReplenishmentPlanValidationService/GetReplenishmentPlanRules and hands what it keeps to the sink of its kind.
func carryReplenishmentPlanRulesNumber(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := inventoryv1.NewReplenishmentPlanValidationServiceClient(conn)
	found, err := source.GetReplenishmentPlanRules(ctx, &inventoryv1.GetReplenishmentPlanRulesRequest{ReplenishmentPlanId: "primary-carry-replenishment-plan-rules-number"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.ReplenishmentPlanValidationService/GetReplenishmentPlanRules: %w", err)
	}
	entry := carryReplenishmentPlanRulesNumberRecord{
		Number:  text.Normalize(found.GetReplenishmentPlan().GetNumber()),
		Status:  found.GetResult().GetStatus(),
		Message: text.Normalize(found.GetResult().GetMessage()),
	}
	return deliverCarryReplenishmentPlanRulesNumber(ctx, "shipping-quote-workflow", entry, conn)
}

// carryReplenishmentPlanRulesNumberDestination is where carryReplenishmentPlanRulesNumber hands each record.
type carryReplenishmentPlanRulesNumberDestination interface {
	Forward(ctx context.Context, rec carryReplenishmentPlanRulesNumberRecord) error
}

// carryReplenishmentPlanRulesNumberRecord is what carryReplenishmentPlanRulesNumber keeps of each GetReplenishmentPlanRules response.
type carryReplenishmentPlanRulesNumberRecord struct {
	Number  string
	Status  string
	Message string
}

// carryReplenishmentPlanRulesNumberComplianceCaseQuery sends records to acme.compliance.v1.ComplianceCaseQueryService.
type carryReplenishmentPlanRulesNumberComplianceCaseQuery struct {
	client compliancev1.ComplianceCaseQueryServiceClient
}

func (s carryReplenishmentPlanRulesNumberComplianceCaseQuery) Forward(ctx context.Context, rec carryReplenishmentPlanRulesNumberRecord) error {
	_, err := s.client.FindComplianceCases(ctx, &compliancev1.FindComplianceCasesRequest{Filter: &compliancev1.FindComplianceCasesRequest_Filter{Region: rec.Message, Query: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.Number}})
	return err
}

// carryReplenishmentPlanRulesNumberShippingQuoteWorkflow writes records to acme.checkout.v1.ShippingQuoteWorkflowService.
type carryReplenishmentPlanRulesNumberShippingQuoteWorkflow struct {
	client checkoutv1.ShippingQuoteWorkflowServiceClient
}

func (s carryReplenishmentPlanRulesNumberShippingQuoteWorkflow) Forward(ctx context.Context, rec carryReplenishmentPlanRulesNumberRecord) error {
	_, err := s.client.PauseShippingQuoteWorkflow(ctx, &checkoutv1.PauseShippingQuoteWorkflowRequest{Reason: rec.Status, ShippingQuote: &checkoutv1.ShippingQuote{ShippingQuoteId: rec.Message}})
	return err
}

// carryReplenishmentPlanRulesNumberLogOnly only logs, for kinds no service takes yet.
type carryReplenishmentPlanRulesNumberLogOnly struct{}

func (carryReplenishmentPlanRulesNumberLogOnly) Forward(ctx context.Context, rec carryReplenishmentPlanRulesNumberRecord) error {
	slog.InfoContext(ctx, "no sink for record", "number", rec.Number)
	return nil
}

// deliverCarryReplenishmentPlanRulesNumber hands a record to the sink of its kind.
func deliverCarryReplenishmentPlanRulesNumber(ctx context.Context, kind string, rec carryReplenishmentPlanRulesNumberRecord, conn grpc.ClientConnInterface) error {
	var sink carryReplenishmentPlanRulesNumberDestination = carryReplenishmentPlanRulesNumberLogOnly{}
	switch kind {
	case "compliance-case-query":
		sink = carryReplenishmentPlanRulesNumberComplianceCaseQuery{client: compliancev1.NewComplianceCaseQueryServiceClient(conn)}
	case "shipping-quote-workflow":
		sink = carryReplenishmentPlanRulesNumberShippingQuoteWorkflow{client: checkoutv1.NewShippingQuoteWorkflowServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
