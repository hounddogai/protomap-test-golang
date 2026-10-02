package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	edgegatewayv1 "github.com/hounddogai/protomap-test-golang/gen/acme/edgegateway/v1"
	travelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/travel/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportPreferenceConflictMessage reads acme.customers.v1.PreferenceSyncService/ResolvePreferenceConflict and hands what it keeps to the sink of its kind.
func exportPreferenceConflictMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := customersv1.NewPreferenceSyncServiceClient(conn)
	got, err := reader.ResolvePreferenceConflict(ctx, &customersv1.ResolvePreferenceConflictRequest{PreferenceId: "main-export-preference-conflict-message"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.PreferenceSyncService/ResolvePreferenceConflict: %w", err)
	}
	row := exportPreferenceConflictMessageRecord{
		Message:       got.GetOutcome().GetMessage(),
		Status:        text.Normalize(got.GetOutcome().GetStatus()),
		ResultMessage: text.Normalize(got.GetResult().GetMessage()),
		ReferenceID:   got.GetOutcome().GetReferenceId(),
	}
	return actOnExportPreferenceConflictMessage(ctx, "route-binding-query", row, conn)
}

// exportPreferenceConflictMessageDestination is where exportPreferenceConflictMessage hands each record.
type exportPreferenceConflictMessageDestination interface {
	Forward(ctx context.Context, rec exportPreferenceConflictMessageRecord) error
}

// exportPreferenceConflictMessageRecord is what exportPreferenceConflictMessage keeps of each ResolvePreferenceConflict response.
type exportPreferenceConflictMessageRecord struct {
	Message       string
	Status        string
	ResultMessage string
	ReferenceID   string
}

// exportPreferenceConflictMessageTrip passes records to acme.travel.v1.TripService.
type exportPreferenceConflictMessageTrip struct{ client travelv1.TripServiceClient }

func (s exportPreferenceConflictMessageTrip) Forward(ctx context.Context, rec exportPreferenceConflictMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetTrip, &travelv1.GetTripRequest{TripId: rec.ReferenceID})
	return err
}

// exportPreferenceConflictMessageRouteBindingQuery hands records to acme.edgegateway.v1.RouteBindingQueryService.
type exportPreferenceConflictMessageRouteBindingQuery struct {
	client edgegatewayv1.RouteBindingQueryServiceClient
}

func (s exportPreferenceConflictMessageRouteBindingQuery) Forward(ctx context.Context, rec exportPreferenceConflictMessageRecord) error {
	_, err := s.client.SummarizeRouteBindings(ctx, &edgegatewayv1.SummarizeRouteBindingsRequest{Details: &edgegatewayv1.SummarizeRouteBindingsRequest_Details{Format: rec.ResultMessage}, RouteBindingId: rec.Message, Reason: rec.Status})
	return err
}

// actOnExportPreferenceConflictMessage runs the action registered for kind.
func actOnExportPreferenceConflictMessage(ctx context.Context, kind string, rec exportPreferenceConflictMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"trip": func(ctx context.Context) error {
			return exportPreferenceConflictMessageTrip{client: travelv1.NewTripServiceClient(conn)}.Forward(ctx, rec)
		},
		"route-binding-query": func(ctx context.Context) error {
			return exportPreferenceConflictMessageRouteBindingQuery{client: edgegatewayv1.NewRouteBindingQueryServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
