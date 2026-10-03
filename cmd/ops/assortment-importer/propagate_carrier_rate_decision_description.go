package main

import (
	"context"
	"fmt"

	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateCarrierRateDecisionDescription reads acme.shipping.v1.CarrierRateValidationService/ExplainCarrierRateDecision and hands what it keeps to the sink of its kind.
func propagateCarrierRateDecisionDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := shippingv1.NewCarrierRateValidationServiceClient(conn)
	reply, err := upstream.ExplainCarrierRateDecision(ctx, &shippingv1.ExplainCarrierRateDecisionRequest{CarrierRateId: "current-propagate-carrier-rate-decision-description"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.CarrierRateValidationService/ExplainCarrierRateDecision: %w", err)
	}
	entry := propagateCarrierRateDecisionDescriptionRecord{
		Description:   reply.GetCarrierRate().GetDescription(),
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
	}
	sinks := map[string]propagateCarrierRateDecisionDescriptionWriter{
		"subscription-plan-query":     propagateCarrierRateDecisionDescriptionSubscriptionPlanQuery{client: subscriptionsv1.NewSubscriptionPlanQueryServiceClient(conn)},
		"merchandising-rule-approval": propagateCarrierRateDecisionDescriptionMerchandisingRuleApproval{client: merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)},
		"restock-decision-validation": propagateCarrierRateDecisionDescriptionRestockDecisionValidation{client: returnsv1.NewRestockDecisionValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "merchandising-rule-approval" {
			continue
		}
		if err := sink.Forward(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// propagateCarrierRateDecisionDescriptionWriter is where propagateCarrierRateDecisionDescription hands each record.
type propagateCarrierRateDecisionDescriptionWriter interface {
	Forward(ctx context.Context, rec propagateCarrierRateDecisionDescriptionRecord) error
}

// propagateCarrierRateDecisionDescriptionRecord is what propagateCarrierRateDecisionDescription keeps of each ExplainCarrierRateDecision response.
type propagateCarrierRateDecisionDescriptionRecord struct {
	Description   string
	CorrelationID string
}

// propagateCarrierRateDecisionDescriptionSubscriptionPlanQuery hands records to acme.subscriptions.v1.SubscriptionPlanQueryService.
type propagateCarrierRateDecisionDescriptionSubscriptionPlanQuery struct {
	client subscriptionsv1.SubscriptionPlanQueryServiceClient
}

func (s propagateCarrierRateDecisionDescriptionSubscriptionPlanQuery) Forward(ctx context.Context, rec propagateCarrierRateDecisionDescriptionRecord) error {
	_, err := s.client.SummarizeSubscriptionPlans(ctx, &subscriptionsv1.SummarizeSubscriptionPlansRequest{SubscriptionPlanId: rec.Description})
	return err
}

// propagateCarrierRateDecisionDescriptionMerchandisingRuleApproval passes records to acme.merchandising.v1.MerchandisingRuleApprovalService.
type propagateCarrierRateDecisionDescriptionMerchandisingRuleApproval struct {
	client merchandisingv1.MerchandisingRuleApprovalServiceClient
}

func (s propagateCarrierRateDecisionDescriptionMerchandisingRuleApproval) Forward(ctx context.Context, rec propagateCarrierRateDecisionDescriptionRecord) error {
	_, err := s.client.ApproveMerchandisingRule(ctx, &merchandisingv1.ApproveMerchandisingRuleRequest{MerchandisingRule: &merchandisingv1.MerchandisingRule{MerchandisingRuleId: rec.Description}})
	return err
}

// propagateCarrierRateDecisionDescriptionRestockDecisionValidation sends records to acme.returns.v1.RestockDecisionValidationService.
type propagateCarrierRateDecisionDescriptionRestockDecisionValidation struct {
	client returnsv1.RestockDecisionValidationServiceClient
}

func (s propagateCarrierRateDecisionDescriptionRestockDecisionValidation) Forward(ctx context.Context, rec propagateCarrierRateDecisionDescriptionRecord) error {
	_, err := grpcx.Call(ctx, s.client.NormalizeRestockDecision, &returnsv1.NormalizeRestockDecisionRequest{RestockDecisionId: rec.Description})
	return err
}
