package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"google.golang.org/grpc"
)

// relayProductVariantName reads acme.catalog.v1.ProductVariantCalculationService/CalculateProductVariant and hands what it keeps to the sink of its kind.
func relayProductVariantName(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewProductVariantCalculationServiceClient(conn)
	resp, err := reader.CalculateProductVariant(ctx, &catalogv1.CalculateProductVariantRequest{ProductVariantId: "nightly-relay-product-variant-name"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductVariantCalculationService/CalculateProductVariant: %w", err)
	}
	rec := relayProductVariantNameRecord{
		Name:             resp.GetProductVariant().GetName(),
		ProductVariantID: resp.GetProductVariant().GetProductVariantId(),
		CurrencyCode:     resp.GetBreakdown().GetCurrencyCode(),
	}
	sinks := map[string]relayProductVariantNameTarget{
		"fraud-rule-validation":    relayProductVariantNameFraudRuleValidation{client: fraudv1.NewFraudRuleValidationServiceClient(conn)},
		"return-request-workflow":  relayProductVariantNameReturnRequestWorkflow{client: returnsv1.NewReturnRequestWorkflowServiceClient(conn)},
		"partner-webhook-workflow": relayProductVariantNamePartnerWebhookWorkflow{client: partnerapiv1.NewPartnerWebhookWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "return-request-workflow" {
			continue
		}
		if err := sink.Push(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// relayProductVariantNameTarget is where relayProductVariantName hands each record.
type relayProductVariantNameTarget interface {
	Push(ctx context.Context, rec relayProductVariantNameRecord) error
}

// relayProductVariantNameRecord is what relayProductVariantName keeps of each CalculateProductVariant response.
type relayProductVariantNameRecord struct {
	Name             string
	ProductVariantID string
	CurrencyCode     string
}

// relayProductVariantNameFraudRuleValidation hands records to acme.fraud.v1.FraudRuleValidationService.
type relayProductVariantNameFraudRuleValidation struct {
	client fraudv1.FraudRuleValidationServiceClient
}

func (s relayProductVariantNameFraudRuleValidation) Push(ctx context.Context, rec relayProductVariantNameRecord) error {
	_, err := s.client.ExplainFraudRuleDecision(ctx, &fraudv1.ExplainFraudRuleDecisionRequest{Reason: rec.Name})
	return err
}

// relayProductVariantNameReturnRequestWorkflow writes records to acme.returns.v1.ReturnRequestWorkflowService.
type relayProductVariantNameReturnRequestWorkflow struct {
	client returnsv1.ReturnRequestWorkflowServiceClient
}

func (s relayProductVariantNameReturnRequestWorkflow) Push(ctx context.Context, rec relayProductVariantNameRecord) error {
	_, err := s.client.AdvanceReturnRequestWorkflow(ctx, &returnsv1.AdvanceReturnRequestWorkflowRequest{ReturnRequest: &returnsv1.ReturnRequest{Notes: rec.CurrencyCode, Number: rec.ProductVariantID}, Details: &returnsv1.AdvanceReturnRequestWorkflowRequest_Details{Step: rec.Name}})
	return err
}

// relayProductVariantNamePartnerWebhookWorkflow passes records to acme.partnerapi.v1.PartnerWebhookWorkflowService.
type relayProductVariantNamePartnerWebhookWorkflow struct {
	client partnerapiv1.PartnerWebhookWorkflowServiceClient
}

func (s relayProductVariantNamePartnerWebhookWorkflow) Push(ctx context.Context, rec relayProductVariantNameRecord) error {
	_, err := s.client.RetryPartnerWebhookWorkflow(ctx, &partnerapiv1.RetryPartnerWebhookWorkflowRequest{PartnerWebhookId: rec.Name, Details: &partnerapiv1.RetryPartnerWebhookWorkflowRequest_Details{InitiatedBy: rec.CurrencyCode}})
	return err
}
