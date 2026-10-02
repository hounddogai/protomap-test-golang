package main

import (
	"context"
	"fmt"

	careplansv1 "github.com/hounddogai/protomap-test-golang/gen/acme/careplans/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	webbffv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webbff/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryCampaignsID reads acme.promotions.v1.CampaignSyncService/SyncCampaigns and hands what it keeps to the sink of its kind.
func carryCampaignsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := promotionsv1.NewCampaignSyncServiceClient(conn)
	reply, err := reader.SyncCampaigns(ctx, &promotionsv1.SyncCampaignsRequest{Reason: "primary-carry-campaigns-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CampaignSyncService/SyncCampaigns: %w", err)
	}
	record := carryCampaignsIDRecord{
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Title:       reply.GetCampaign().GetTitle(),
		Status:      reply.GetOutcome().GetStatus(),
	}
	sinks := map[string]carryCampaignsIDTarget{
		"page-composition": carryCampaignsIDPageComposition{client: webbffv1.NewPageCompositionServiceClient(conn)},
		"care-plan":        carryCampaignsIDCarePlan{client: careplansv1.NewCarePlanServiceClient(conn)},
	}
	return routeCarryCampaignsID(ctx, "care-plan", record, sinks)
}

// carryCampaignsIDTarget is where carryCampaignsID hands each record.
type carryCampaignsIDTarget interface {
	Apply(ctx context.Context, rec carryCampaignsIDRecord) error
}

// carryCampaignsIDRecord is what carryCampaignsID keeps of each SyncCampaigns response.
type carryCampaignsIDRecord struct {
	ReferenceID string
	Title       string
	Status      string
}

// carryCampaignsIDPageComposition hands records to acme.webbff.v1.PageCompositionService.
type carryCampaignsIDPageComposition struct {
	client webbffv1.PageCompositionServiceClient
}

func (s carryCampaignsIDPageComposition) Apply(ctx context.Context, rec carryCampaignsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ClonePageComposition, &webbffv1.ClonePageCompositionRequest{PageComposition: &webbffv1.PageComposition{PageCompositionId: rec.Title}})
	return err
}

// carryCampaignsIDCarePlan sends records to acme.careplans.v1.CarePlanService.
type carryCampaignsIDCarePlan struct {
	client careplansv1.CarePlanServiceClient
}

func (s carryCampaignsIDCarePlan) Apply(ctx context.Context, rec carryCampaignsIDRecord) error {
	_, err := s.client.CloneCarePlan(ctx, &careplansv1.CloneCarePlanRequest{CarePlan: &careplansv1.CarePlan{Notes: rec.ReferenceID}})
	return err
}

// routeCarryCampaignsID hands a record to the sink registered for kind.
func routeCarryCampaignsID(ctx context.Context, kind string, rec carryCampaignsIDRecord, sinks map[string]carryCampaignsIDTarget) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Apply(ctx, rec)
}
