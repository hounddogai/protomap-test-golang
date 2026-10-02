package main

import (
	"context"
	"fmt"

	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	modelregistryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/modelregistry/v1"
	venuesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/venues/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncVenueEligibilityStatus reads acme.venues.v1.VenueValidationService/CheckVenueEligibility and hands what it keeps to the sink of its kind.
func syncVenueEligibilityStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := venuesv1.NewVenueValidationServiceClient(conn)
	resp, err := origin.CheckVenueEligibility(ctx, &venuesv1.CheckVenueEligibilityRequest{Reason: "main-sync-venue-eligibility-status"})
	if err != nil {
		return fmt.Errorf("acme.venues.v1.VenueValidationService/CheckVenueEligibility: %w", err)
	}
	row := syncVenueEligibilityStatusRecord{
		Status: text.Normalize(resp.GetResult().GetStatus()),
		Code:   resp.GetVenue().GetCode(),
	}
	return actOnSyncVenueEligibilityStatus(ctx, "replenishment-plan-approval", row, conn)
}

// syncVenueEligibilityStatusSink is where syncVenueEligibilityStatus hands each record.
type syncVenueEligibilityStatusSink interface {
	Push(ctx context.Context, rec syncVenueEligibilityStatusRecord) error
}

// syncVenueEligibilityStatusRecord is what syncVenueEligibilityStatus keeps of each CheckVenueEligibility response.
type syncVenueEligibilityStatusRecord struct {
	Status string
	Code   string
}

// syncVenueEligibilityStatusRegisteredModel writes records to acme.modelregistry.v1.RegisteredModelService.
type syncVenueEligibilityStatusRegisteredModel struct {
	client modelregistryv1.RegisteredModelServiceClient
}

func (s syncVenueEligibilityStatusRegisteredModel) Push(ctx context.Context, rec syncVenueEligibilityStatusRecord) error {
	_, err := s.client.UpdateRegisteredModel(ctx, &modelregistryv1.UpdateRegisteredModelRequest{RegisteredModel: &modelregistryv1.RegisteredModel{Name: rec.Code}})
	return err
}

// syncVenueEligibilityStatusReplenishmentPlanApproval sends records to acme.inventory.v1.ReplenishmentPlanApprovalService.
type syncVenueEligibilityStatusReplenishmentPlanApproval struct {
	client inventoryv1.ReplenishmentPlanApprovalServiceClient
}

func (s syncVenueEligibilityStatusReplenishmentPlanApproval) Push(ctx context.Context, rec syncVenueEligibilityStatusRecord) error {
	_, err := s.client.ApproveReplenishmentPlan(ctx, &inventoryv1.ApproveReplenishmentPlanRequest{Details: &inventoryv1.ApproveReplenishmentPlanRequest_Details{ApproverEmail: rec.Status}})
	return err
}

// actOnSyncVenueEligibilityStatus runs the action registered for kind.
func actOnSyncVenueEligibilityStatus(ctx context.Context, kind string, rec syncVenueEligibilityStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"registered-model": func(ctx context.Context) error {
			return syncVenueEligibilityStatusRegisteredModel{client: modelregistryv1.NewRegisteredModelServiceClient(conn)}.Push(ctx, rec)
		},
		"replenishment-plan-approval": func(ctx context.Context) error {
			return syncVenueEligibilityStatusReplenishmentPlanApproval{client: inventoryv1.NewReplenishmentPlanApprovalServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
