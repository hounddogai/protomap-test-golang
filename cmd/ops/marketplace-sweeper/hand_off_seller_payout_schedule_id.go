package main

import (
	"context"
	"fmt"

	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	yardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/yards/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffSellerPayoutScheduleID reads acme.sellers.v1.SellerPayoutScheduleLifecycleService/TerminateSellerPayoutSchedule and hands what it keeps to the sink of its kind.
func handOffSellerPayoutScheduleID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := sellersv1.NewSellerPayoutScheduleLifecycleServiceClient(conn)
	resp, err := origin.TerminateSellerPayoutSchedule(ctx, &sellersv1.TerminateSellerPayoutScheduleRequest{Reason: "default-hand-off-seller-payout-schedule-id"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerPayoutScheduleLifecycleService/TerminateSellerPayoutSchedule: %w", err)
	}
	row := handOffSellerPayoutScheduleIDRecord{
		ReferenceID:            resp.GetOutcome().GetReferenceId(),
		Message:                resp.GetResult().GetMessage(),
		SellerPayoutScheduleID: resp.GetSellerPayoutSchedule().GetSellerPayoutScheduleId(),
	}
	sinks := map[string]handOffSellerPayoutScheduleIDSink{
		"partner-integration-integration": handOffSellerPayoutScheduleIDPartnerIntegrationIntegration{client: partnerapiv1.NewPartnerIntegrationIntegrationServiceClient(conn)},
		"campaign-lifecycle":              handOffSellerPayoutScheduleIDCampaignLifecycle{client: promotionsv1.NewCampaignLifecycleServiceClient(conn)},
		"yard":                            handOffSellerPayoutScheduleIDYard{client: yardsv1.NewYardServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "campaign-lifecycle" {
			continue
		}
		if err := sink.Push(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// handOffSellerPayoutScheduleIDSink is where handOffSellerPayoutScheduleID hands each record.
type handOffSellerPayoutScheduleIDSink interface {
	Push(ctx context.Context, rec handOffSellerPayoutScheduleIDRecord) error
}

// handOffSellerPayoutScheduleIDRecord is what handOffSellerPayoutScheduleID keeps of each TerminateSellerPayoutSchedule response.
type handOffSellerPayoutScheduleIDRecord struct {
	ReferenceID            string
	Message                string
	SellerPayoutScheduleID string
}

// handOffSellerPayoutScheduleIDPartnerIntegrationIntegration writes records to acme.partnerapi.v1.PartnerIntegrationIntegrationService.
type handOffSellerPayoutScheduleIDPartnerIntegrationIntegration struct {
	client partnerapiv1.PartnerIntegrationIntegrationServiceClient
}

func (s handOffSellerPayoutScheduleIDPartnerIntegrationIntegration) Push(ctx context.Context, rec handOffSellerPayoutScheduleIDRecord) error {
	_, err := s.client.AcknowledgePartnerIntegrationEvent(ctx, &partnerapiv1.AcknowledgePartnerIntegrationEventRequest{Details: &partnerapiv1.AcknowledgePartnerIntegrationEventRequest_Details{SourceSystem: rec.SellerPayoutScheduleID, Endpoint: rec.Message}})
	return err
}

// handOffSellerPayoutScheduleIDCampaignLifecycle passes records to acme.promotions.v1.CampaignLifecycleService.
type handOffSellerPayoutScheduleIDCampaignLifecycle struct {
	client promotionsv1.CampaignLifecycleServiceClient
}

func (s handOffSellerPayoutScheduleIDCampaignLifecycle) Push(ctx context.Context, rec handOffSellerPayoutScheduleIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ScheduleCampaignExpiry, &promotionsv1.ScheduleCampaignExpiryRequest{CampaignId: rec.Message})
	return err
}

// handOffSellerPayoutScheduleIDYard hands records to acme.yards.v1.YardService.
type handOffSellerPayoutScheduleIDYard struct{ client yardsv1.YardServiceClient }

func (s handOffSellerPayoutScheduleIDYard) Push(ctx context.Context, rec handOffSellerPayoutScheduleIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneYard, &yardsv1.CloneYardRequest{Yard: &yardsv1.Yard{Name: rec.Message}})
	return err
}
