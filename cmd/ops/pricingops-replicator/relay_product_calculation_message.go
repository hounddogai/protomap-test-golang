package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayProductCalculationMessage reads acme.catalog.v1.ProductCalculationService/ExplainProductCalculation and hands what it keeps to the sink of its kind.
func relayProductCalculationMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewProductCalculationServiceClient(conn)
	resp, err := reader.ExplainProductCalculation(ctx, &catalogv1.ExplainProductCalculationRequest{ProductId: "current-relay-product-calculation-message"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductCalculationService/ExplainProductCalculation: %w", err)
	}
	record := relayProductCalculationMessageRecord{
		Message:       resp.GetOutcome().GetMessage(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
	}
	registry := map[string]relayProductCalculationMessageSink{}
	for _, entry := range []struct {
		kind string
		sink relayProductCalculationMessageSink
	}{
		{"risk-assessment-validation", relayProductCalculationMessageRiskAssessmentValidation{client: fraudv1.NewRiskAssessmentValidationServiceClient(conn)}},
		{"subscription-plan-validation", relayProductCalculationMessageSubscriptionPlanValidation{client: subscriptionsv1.NewSubscriptionPlanValidationServiceClient(conn)}},
		{"redemption-import", relayProductCalculationMessageRedemptionImport{client: promotionsv1.NewRedemptionImportServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["subscription-plan-validation"].Apply(ctx, record)
}

// relayProductCalculationMessageSink is where relayProductCalculationMessage hands each record.
type relayProductCalculationMessageSink interface {
	Apply(ctx context.Context, rec relayProductCalculationMessageRecord) error
}

// relayProductCalculationMessageRecord is what relayProductCalculationMessage keeps of each ExplainProductCalculation response.
type relayProductCalculationMessageRecord struct {
	Message       string
	CorrelationID string
}

// relayProductCalculationMessageRiskAssessmentValidation passes records to acme.fraud.v1.RiskAssessmentValidationService.
type relayProductCalculationMessageRiskAssessmentValidation struct {
	client fraudv1.RiskAssessmentValidationServiceClient
}

func (s relayProductCalculationMessageRiskAssessmentValidation) Apply(ctx context.Context, rec relayProductCalculationMessageRecord) error {
	_, err := s.client.ValidateRiskAssessment(ctx, &fraudv1.ValidateRiskAssessmentRequest{RiskAssessment: &fraudv1.RiskAssessment{Subject: rec.CorrelationID}, RiskAssessmentId: rec.Message})
	return err
}

// relayProductCalculationMessageSubscriptionPlanValidation sends records to acme.subscriptions.v1.SubscriptionPlanValidationService.
type relayProductCalculationMessageSubscriptionPlanValidation struct {
	client subscriptionsv1.SubscriptionPlanValidationServiceClient
}

func (s relayProductCalculationMessageSubscriptionPlanValidation) Apply(ctx context.Context, rec relayProductCalculationMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckSubscriptionPlanEligibility, &subscriptionsv1.CheckSubscriptionPlanEligibilityRequest{SubscriptionPlan: &subscriptionsv1.SubscriptionPlan{Name: rec.Message}, SubscriptionPlanId: rec.CorrelationID})
	return err
}

// relayProductCalculationMessageRedemptionImport passes records to acme.promotions.v1.RedemptionImportService.
type relayProductCalculationMessageRedemptionImport struct {
	client promotionsv1.RedemptionImportServiceClient
}

func (s relayProductCalculationMessageRedemptionImport) Apply(ctx context.Context, rec relayProductCalculationMessageRecord) error {
	_, err := s.client.CancelRedemptionImport(ctx, &promotionsv1.CancelRedemptionImportRequest{Details: &promotionsv1.CancelRedemptionImportRequest_Details{ReasonCode: rec.CorrelationID}})
	return err
}
