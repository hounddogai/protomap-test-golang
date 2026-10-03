package main

import (
	"context"
	"fmt"

	fleetv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fleet/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"google.golang.org/grpc"
)

// pushGetVehiclesID reads acme.fleet.v1.VehicleService/BatchGetVehicles and hands what it keeps to the sink of its kind.
func pushGetVehiclesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := fleetv1.NewVehicleServiceClient(conn)
	reply, err := origin.BatchGetVehicles(ctx, &fleetv1.BatchGetVehiclesRequest{})
	if err != nil {
		return fmt.Errorf("acme.fleet.v1.VehicleService/BatchGetVehicles: %w", err)
	}
	record := pushGetVehiclesIDRecord{
		CorrelationID: reply.GetResult().GetCorrelationId(),
		NextPageToken: reply.GetPageInfo().GetNextPageToken(),
	}
	sinks := map[string]pushGetVehiclesIDTarget{
		"promotion-reporting":            pushGetVehiclesIDPromotionReporting{client: promotionsv1.NewPromotionReportingServiceClient(conn)},
		"fulfillment-exception-workflow": pushGetVehiclesIDFulfillmentExceptionWorkflow{client: fulfillmentv1.NewFulfillmentExceptionWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "fulfillment-exception-workflow" {
			continue
		}
		if err := sink.Deliver(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// pushGetVehiclesIDTarget is where pushGetVehiclesID hands each record.
type pushGetVehiclesIDTarget interface {
	Deliver(ctx context.Context, rec pushGetVehiclesIDRecord) error
}

// pushGetVehiclesIDRecord is what pushGetVehiclesID keeps of each BatchGetVehicles response.
type pushGetVehiclesIDRecord struct {
	CorrelationID string
	NextPageToken string
}

// pushGetVehiclesIDPromotionReporting writes records to acme.promotions.v1.PromotionReportingService.
type pushGetVehiclesIDPromotionReporting struct {
	client promotionsv1.PromotionReportingServiceClient
}

func (s pushGetVehiclesIDPromotionReporting) Deliver(ctx context.Context, rec pushGetVehiclesIDRecord) error {
	_, err := s.client.SharePromotionReport(ctx, &promotionsv1.SharePromotionReportRequest{Reason: rec.NextPageToken})
	return err
}

// pushGetVehiclesIDFulfillmentExceptionWorkflow writes records to acme.fulfillment.v1.FulfillmentExceptionWorkflowService.
type pushGetVehiclesIDFulfillmentExceptionWorkflow struct {
	client fulfillmentv1.FulfillmentExceptionWorkflowServiceClient
}

func (s pushGetVehiclesIDFulfillmentExceptionWorkflow) Deliver(ctx context.Context, rec pushGetVehiclesIDRecord) error {
	_, err := s.client.PauseFulfillmentExceptionWorkflow(ctx, &fulfillmentv1.PauseFulfillmentExceptionWorkflowRequest{Reason: rec.NextPageToken, Details: &fulfillmentv1.PauseFulfillmentExceptionWorkflowRequest_Details{InitiatedBy: rec.CorrelationID}})
	return err
}
