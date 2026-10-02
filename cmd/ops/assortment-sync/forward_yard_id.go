package main

import (
	"context"
	"fmt"

	careplansv1 "github.com/hounddogai/protomap-test-golang/gen/acme/careplans/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	yardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/yards/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// forwardYardID reads acme.yards.v1.YardCalculationService/SimulateYard and hands what it keeps to the sink of its kind.
func forwardYardID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := yardsv1.NewYardCalculationServiceClient(conn)
	reply, err := origin.SimulateYard(ctx, &yardsv1.SimulateYardRequest{Reason: "default-forward-yard-id"})
	if err != nil {
		return fmt.Errorf("acme.yards.v1.YardCalculationService/SimulateYard: %w", err)
	}
	rec := forwardYardIDRecord{
		YardID:        text.Normalize(reply.GetYard().GetYardId()),
		Code:          reply.GetYard().GetCode(),
		Name:          reply.GetYard().GetName(),
		CorrelationID: reply.GetResult().GetCorrelationId(),
	}
	registry := map[string]forwardYardIDDestination{}
	for _, entry := range []struct {
		kind string
		sink forwardYardIDDestination
	}{
		{"order-workflow", forwardYardIDOrderWorkflow{client: ordersv1.NewOrderWorkflowServiceClient(conn)}},
		{"care-plan-calculation", forwardYardIDCarePlanCalculation{client: careplansv1.NewCarePlanCalculationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["care-plan-calculation"].Apply(ctx, rec)
}

// forwardYardIDDestination is where forwardYardID hands each record.
type forwardYardIDDestination interface {
	Apply(ctx context.Context, rec forwardYardIDRecord) error
}

// forwardYardIDRecord is what forwardYardID keeps of each SimulateYard response.
type forwardYardIDRecord struct {
	YardID        string
	Code          string
	Name          string
	CorrelationID string
}

// forwardYardIDOrderWorkflow hands records to acme.orders.v1.OrderWorkflowService.
type forwardYardIDOrderWorkflow struct {
	client ordersv1.OrderWorkflowServiceClient
}

func (s forwardYardIDOrderWorkflow) Apply(ctx context.Context, rec forwardYardIDRecord) error {
	_, err := s.client.RetryOrderWorkflow(ctx, &ordersv1.RetryOrderWorkflowRequest{Order: &ordersv1.Order{OrderId: rec.CorrelationID, Notes: rec.Code}})
	return err
}

// forwardYardIDCarePlanCalculation sends records to acme.careplans.v1.CarePlanCalculationService.
type forwardYardIDCarePlanCalculation struct {
	client careplansv1.CarePlanCalculationServiceClient
}

func (s forwardYardIDCarePlanCalculation) Apply(ctx context.Context, rec forwardYardIDRecord) error {
	_, err := s.client.SimulateCarePlan(ctx, &careplansv1.SimulateCarePlanRequest{CarePlan: &careplansv1.CarePlan{Number: rec.Name, CarePlanId: rec.CorrelationID}, CarePlanId: rec.Code})
	return err
}
