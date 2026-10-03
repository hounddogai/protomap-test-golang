package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	driverappv1 "github.com/hounddogai/protomap-test-golang/gen/acme/driverapp/v1"
	modelregistryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/modelregistry/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	routingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/routing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// propagateDriverHomeID reads acme.driverapp.v1.DriverHomeService/UpdateDriverHome and hands what it keeps to the sink of its kind.
func propagateDriverHomeID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := driverappv1.NewDriverHomeServiceClient(conn)
	got, err := upstream.UpdateDriverHome(ctx, &driverappv1.UpdateDriverHomeRequest{})
	if err != nil {
		return fmt.Errorf("acme.driverapp.v1.DriverHomeService/UpdateDriverHome: %w", err)
	}
	entry := propagateDriverHomeIDRecord{
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Message:       text.Normalize(got.GetResult().GetMessage()),
	}
	sinks := map[string]propagateDriverHomeIDTarget{
		"patient-calculation":        propagateDriverHomeIDPatientCalculation{client: patientsv1.NewPatientCalculationServiceClient(conn)},
		"price-override-calculation": propagateDriverHomeIDPriceOverrideCalculation{client: pricingv1.NewPriceOverrideCalculationServiceClient(conn)},
		"registered-model-query":     propagateDriverHomeIDRegisteredModelQuery{client: modelregistryv1.NewRegisteredModelQueryServiceClient(conn)},
		"route":                      propagateDriverHomeIDRoute{client: routingv1.NewRouteServiceClient(conn)},
	}
	return routePropagateDriverHomeID(ctx, "route", entry, sinks)
}

// propagateDriverHomeIDTarget is where propagateDriverHomeID hands each record.
type propagateDriverHomeIDTarget interface {
	Send(ctx context.Context, rec propagateDriverHomeIDRecord) error
}

// propagateDriverHomeIDRecord is what propagateDriverHomeID keeps of each UpdateDriverHome response.
type propagateDriverHomeIDRecord struct {
	CorrelationID string
	Message       string
}

// propagateDriverHomeIDPatientCalculation hands records to acme.patients.v1.PatientCalculationService.
type propagateDriverHomeIDPatientCalculation struct {
	client patientsv1.PatientCalculationServiceClient
}

func (s propagateDriverHomeIDPatientCalculation) Send(ctx context.Context, rec propagateDriverHomeIDRecord) error {
	_, err := s.client.ExplainPatientCalculation(ctx, &patientsv1.ExplainPatientCalculationRequest{Patient: &patientsv1.Patient{PatientId: rec.CorrelationID}, Reason: rec.Message})
	return err
}

// propagateDriverHomeIDPriceOverrideCalculation hands records to acme.pricing.v1.PriceOverrideCalculationService.
type propagateDriverHomeIDPriceOverrideCalculation struct {
	client pricingv1.PriceOverrideCalculationServiceClient
}

func (s propagateDriverHomeIDPriceOverrideCalculation) Send(ctx context.Context, rec propagateDriverHomeIDRecord) error {
	_, err := s.client.ExplainPriceOverrideCalculation(ctx, &pricingv1.ExplainPriceOverrideCalculationRequest{PriceOverride: &pricingv1.PriceOverride{Description: rec.CorrelationID}})
	return err
}

// propagateDriverHomeIDRegisteredModelQuery passes records to acme.modelregistry.v1.RegisteredModelQueryService.
type propagateDriverHomeIDRegisteredModelQuery struct {
	client modelregistryv1.RegisteredModelQueryServiceClient
}

func (s propagateDriverHomeIDRegisteredModelQuery) Send(ctx context.Context, rec propagateDriverHomeIDRecord) error {
	_, err := s.client.CountRegisteredModels(ctx, &modelregistryv1.CountRegisteredModelsRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// propagateDriverHomeIDRoute hands records to acme.routing.v1.RouteService.
type propagateDriverHomeIDRoute struct{ client routingv1.RouteServiceClient }

func (s propagateDriverHomeIDRoute) Send(ctx context.Context, rec propagateDriverHomeIDRecord) error {
	_, err := s.client.ListRoutes(ctx, &routingv1.ListRoutesRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}, Filter: &routingv1.ListRoutesRequest_Filter{OwnerId: rec.CorrelationID}})
	return err
}

// routePropagateDriverHomeID hands a record to the sink registered for kind.
func routePropagateDriverHomeID(ctx context.Context, kind string, rec propagateDriverHomeIDRecord, sinks map[string]propagateDriverHomeIDTarget) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
