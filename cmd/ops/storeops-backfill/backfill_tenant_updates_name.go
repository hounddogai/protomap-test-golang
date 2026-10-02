package main

import (
	"context"
	"fmt"

	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillTenantUpdatesName reads acme.identity.v1.TenantNotificationService/UnsubscribeTenantUpdates and hands what it keeps to the sink of its kind.
func backfillTenantUpdatesName(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := identityv1.NewTenantNotificationServiceClient(conn)
	resp, err := source.UnsubscribeTenantUpdates(ctx, &identityv1.UnsubscribeTenantUpdatesRequest{TenantId: "main-backfill-tenant-updates-name"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.TenantNotificationService/UnsubscribeTenantUpdates: %w", err)
	}
	rec := backfillTenantUpdatesNameRecord{
		Name:           text.Normalize(resp.GetTenant().GetName()),
		Message:        text.Normalize(resp.GetResult().GetMessage()),
		OutcomeMessage: resp.GetOutcome().GetMessage(),
	}
	sinks := map[string]backfillTenantUpdatesNameWriter{
		"fuel-card-query":        backfillTenantUpdatesNameFuelCardQuery{client: fuelv1.NewFuelCardQueryServiceClient(conn)},
		"partner-order-workflow": backfillTenantUpdatesNamePartnerOrderWorkflow{client: partnerapiv1.NewPartnerOrderWorkflowServiceClient(conn)},
	}
	return routeBackfillTenantUpdatesName(ctx, "fuel-card-query", rec, sinks)
}

// backfillTenantUpdatesNameWriter is where backfillTenantUpdatesName hands each record.
type backfillTenantUpdatesNameWriter interface {
	Push(ctx context.Context, rec backfillTenantUpdatesNameRecord) error
}

// backfillTenantUpdatesNameRecord is what backfillTenantUpdatesName keeps of each UnsubscribeTenantUpdates response.
type backfillTenantUpdatesNameRecord struct {
	Name           string
	Message        string
	OutcomeMessage string
}

// backfillTenantUpdatesNameFuelCardQuery writes records to acme.fuel.v1.FuelCardQueryService.
type backfillTenantUpdatesNameFuelCardQuery struct {
	client fuelv1.FuelCardQueryServiceClient
}

func (s backfillTenantUpdatesNameFuelCardQuery) Push(ctx context.Context, rec backfillTenantUpdatesNameRecord) error {
	_, err := s.client.BrowseFuelCards(ctx, &fuelv1.BrowseFuelCardsRequest{Filter: &fuelv1.BrowseFuelCardsRequest_Filter{Region: rec.OutcomeMessage, OwnerId: rec.Message}, OrderBy: rec.Name})
	return err
}

// backfillTenantUpdatesNamePartnerOrderWorkflow sends records to acme.partnerapi.v1.PartnerOrderWorkflowService.
type backfillTenantUpdatesNamePartnerOrderWorkflow struct {
	client partnerapiv1.PartnerOrderWorkflowServiceClient
}

func (s backfillTenantUpdatesNamePartnerOrderWorkflow) Push(ctx context.Context, rec backfillTenantUpdatesNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryPartnerOrderWorkflow, &partnerapiv1.RetryPartnerOrderWorkflowRequest{PartnerOrder: &partnerapiv1.PartnerOrder{Notes: rec.Message}})
	return err
}

// routeBackfillTenantUpdatesName hands a record to the sink registered for kind.
func routeBackfillTenantUpdatesName(ctx context.Context, kind string, rec backfillTenantUpdatesNameRecord, sinks map[string]backfillTenantUpdatesNameWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Push(ctx, rec)
}
