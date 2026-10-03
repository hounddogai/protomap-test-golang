package main

import (
	"context"
	"fmt"

	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateReplenishmentPlanRatesID reads acme.inventory.v1.ReplenishmentPlanCalculationService/GetReplenishmentPlanRates and hands what it keeps to the sink of its kind.
func propagateReplenishmentPlanRatesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := inventoryv1.NewReplenishmentPlanCalculationServiceClient(conn)
	reply, err := reader.GetReplenishmentPlanRates(ctx, &inventoryv1.GetReplenishmentPlanRatesRequest{ReplenishmentPlanId: "main-propagate-replenishment-plan-rates-id"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.ReplenishmentPlanCalculationService/GetReplenishmentPlanRates: %w", err)
	}
	rec := propagateReplenishmentPlanRatesIDRecord{
		CorrelationID:       text.Normalize(reply.GetResult().GetCorrelationId()),
		Status:              reply.GetResult().GetStatus(),
		Message:             reply.GetResult().GetMessage(),
		ReplenishmentPlanID: reply.GetReplenishmentPlan().GetReplenishmentPlanId(),
	}
	sinks := map[string]propagateReplenishmentPlanRatesIDTarget{
		"delivery":                   propagateReplenishmentPlanRatesIDDelivery{client: deliveriesv1.NewDeliveryServiceClient(conn)},
		"risk-assessment-validation": propagateReplenishmentPlanRatesIDRiskAssessmentValidation{client: fraudv1.NewRiskAssessmentValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "risk-assessment-validation" {
			continue
		}
		if err := sink.Send(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// propagateReplenishmentPlanRatesIDTarget is where propagateReplenishmentPlanRatesID hands each record.
type propagateReplenishmentPlanRatesIDTarget interface {
	Send(ctx context.Context, rec propagateReplenishmentPlanRatesIDRecord) error
}

// propagateReplenishmentPlanRatesIDRecord is what propagateReplenishmentPlanRatesID keeps of each GetReplenishmentPlanRates response.
type propagateReplenishmentPlanRatesIDRecord struct {
	CorrelationID       string
	Status              string
	Message             string
	ReplenishmentPlanID string
}

// propagateReplenishmentPlanRatesIDDelivery passes records to acme.deliveries.v1.DeliveryService.
type propagateReplenishmentPlanRatesIDDelivery struct {
	client deliveriesv1.DeliveryServiceClient
}

func (s propagateReplenishmentPlanRatesIDDelivery) Send(ctx context.Context, rec propagateReplenishmentPlanRatesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchDeliveries, &deliveriesv1.SearchDeliveriesRequest{Filter: &deliveriesv1.SearchDeliveriesRequest_Filter{Query: rec.CorrelationID}})
	return err
}

// propagateReplenishmentPlanRatesIDRiskAssessmentValidation passes records to acme.fraud.v1.RiskAssessmentValidationService.
type propagateReplenishmentPlanRatesIDRiskAssessmentValidation struct {
	client fraudv1.RiskAssessmentValidationServiceClient
}

func (s propagateReplenishmentPlanRatesIDRiskAssessmentValidation) Send(ctx context.Context, rec propagateReplenishmentPlanRatesIDRecord) error {
	_, err := s.client.PreviewRiskAssessment(ctx, &fraudv1.PreviewRiskAssessmentRequest{RiskAssessmentId: rec.Message, RiskAssessment: &fraudv1.RiskAssessment{Subject: rec.ReplenishmentPlanID}})
	return err
}
