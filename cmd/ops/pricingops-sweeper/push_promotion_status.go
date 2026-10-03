package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushPromotionStatus reads acme.promotions.v1.PromotionLifecycleService/ReinstatePromotion and hands what it keeps to the sink of its kind.
func pushPromotionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := promotionsv1.NewPromotionLifecycleServiceClient(conn)
	found, err := reader.ReinstatePromotion(ctx, &promotionsv1.ReinstatePromotionRequest{PromotionId: "current-push-promotion-status"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionLifecycleService/ReinstatePromotion: %w", err)
	}
	row := pushPromotionStatusRecord{
		Status:      text.Normalize(found.GetResult().GetStatus()),
		Description: text.Normalize(found.GetPromotion().GetDescription()),
	}
	sinks := map[string]pushPromotionStatusSink{
		"price-override-validation": pushPromotionStatusPriceOverrideValidation{client: pricingv1.NewPriceOverrideValidationServiceClient(conn)},
		"partner-order-integration": pushPromotionStatusPartnerOrderIntegration{client: partnerapiv1.NewPartnerOrderIntegrationServiceClient(conn)},
		"product-workflow":          pushPromotionStatusProductWorkflow{client: catalogv1.NewProductWorkflowServiceClient(conn)},
	}
	return routePushPromotionStatus(ctx, "price-override-validation", row, sinks)
}

// pushPromotionStatusSink is where pushPromotionStatus hands each record.
type pushPromotionStatusSink interface {
	Send(ctx context.Context, rec pushPromotionStatusRecord) error
}

// pushPromotionStatusRecord is what pushPromotionStatus keeps of each ReinstatePromotion response.
type pushPromotionStatusRecord struct {
	Status      string
	Description string
}

// pushPromotionStatusPriceOverrideValidation hands records to acme.pricing.v1.PriceOverrideValidationService.
type pushPromotionStatusPriceOverrideValidation struct {
	client pricingv1.PriceOverrideValidationServiceClient
}

func (s pushPromotionStatusPriceOverrideValidation) Send(ctx context.Context, rec pushPromotionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainPriceOverrideDecision, &pricingv1.ExplainPriceOverrideDecisionRequest{Details: &pricingv1.ExplainPriceOverrideDecisionRequest_Details{Locale: rec.Status}})
	return err
}

// pushPromotionStatusPartnerOrderIntegration sends records to acme.partnerapi.v1.PartnerOrderIntegrationService.
type pushPromotionStatusPartnerOrderIntegration struct {
	client partnerapiv1.PartnerOrderIntegrationServiceClient
}

func (s pushPromotionStatusPartnerOrderIntegration) Send(ctx context.Context, rec pushPromotionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReplayPartnerOrderEvents, &partnerapiv1.ReplayPartnerOrderEventsRequest{Reason: rec.Description, Details: &partnerapiv1.ReplayPartnerOrderEventsRequest_Details{MessageId: rec.Status}})
	return err
}

// pushPromotionStatusProductWorkflow passes records to acme.catalog.v1.ProductWorkflowService.
type pushPromotionStatusProductWorkflow struct {
	client catalogv1.ProductWorkflowServiceClient
}

func (s pushPromotionStatusProductWorkflow) Send(ctx context.Context, rec pushPromotionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryProductWorkflow, &catalogv1.RetryProductWorkflowRequest{Details: &catalogv1.RetryProductWorkflowRequest_Details{Step: rec.Status}})
	return err
}

// routePushPromotionStatus hands a record to the sink registered for kind.
func routePushPromotionStatus(ctx context.Context, kind string, rec pushPromotionStatusRecord, sinks map[string]pushPromotionStatusSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
