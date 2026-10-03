package main

import (
	"context"
	"fmt"

	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushHouseholdWorkflowsStatus reads acme.customers.v1.HouseholdWorkflowService/ListHouseholdWorkflows and hands what it keeps to the sink of its kind.
func pushHouseholdWorkflowsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := customersv1.NewHouseholdWorkflowServiceClient(conn)
	reply, err := source.ListHouseholdWorkflows(ctx, &customersv1.ListHouseholdWorkflowsRequest{OrderBy: "main-push-household-workflows-status"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.HouseholdWorkflowService/ListHouseholdWorkflows: %w", err)
	}
	record := pushHouseholdWorkflowsStatusRecord{
		Status:        reply.GetResult().GetStatus(),
		Message:       reply.GetResult().GetMessage(),
		NextPageToken: reply.GetPageInfo().GetNextPageToken(),
	}
	return actOnPushHouseholdWorkflowsStatus(ctx, "partner-integration-integration", record, conn)
}

// pushHouseholdWorkflowsStatusTarget is where pushHouseholdWorkflowsStatus hands each record.
type pushHouseholdWorkflowsStatusTarget interface {
	Forward(ctx context.Context, rec pushHouseholdWorkflowsStatusRecord) error
}

// pushHouseholdWorkflowsStatusRecord is what pushHouseholdWorkflowsStatus keeps of each ListHouseholdWorkflows response.
type pushHouseholdWorkflowsStatusRecord struct {
	Status        string
	Message       string
	NextPageToken string
}

// pushHouseholdWorkflowsStatusPartnerIntegrationIntegration sends records to acme.partnerapi.v1.PartnerIntegrationIntegrationService.
type pushHouseholdWorkflowsStatusPartnerIntegrationIntegration struct {
	client partnerapiv1.PartnerIntegrationIntegrationServiceClient
}

func (s pushHouseholdWorkflowsStatusPartnerIntegrationIntegration) Forward(ctx context.Context, rec pushHouseholdWorkflowsStatusRecord) error {
	_, err := s.client.ConnectPartnerIntegrationSource(ctx, &partnerapiv1.ConnectPartnerIntegrationSourceRequest{PartnerIntegrationId: rec.Message, Details: &partnerapiv1.ConnectPartnerIntegrationSourceRequest_Details{MessageId: rec.Status, SourceSystem: rec.NextPageToken}})
	return err
}

// pushHouseholdWorkflowsStatusBroadcast hands records to acme.broadcasts.v1.BroadcastService.
type pushHouseholdWorkflowsStatusBroadcast struct {
	client broadcastsv1.BroadcastServiceClient
}

func (s pushHouseholdWorkflowsStatusBroadcast) Forward(ctx context.Context, rec pushHouseholdWorkflowsStatusRecord) error {
	_, err := s.client.GetBroadcast(ctx, &broadcastsv1.GetBroadcastRequest{BroadcastId: rec.Status})
	return err
}

// pushHouseholdWorkflowsStatusWatchlistValidation hands records to acme.fraud.v1.WatchlistValidationService.
type pushHouseholdWorkflowsStatusWatchlistValidation struct {
	client fraudv1.WatchlistValidationServiceClient
}

func (s pushHouseholdWorkflowsStatusWatchlistValidation) Forward(ctx context.Context, rec pushHouseholdWorkflowsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ScoreWatchlist, &fraudv1.ScoreWatchlistRequest{Watchlist: &fraudv1.Watchlist{WatchlistId: rec.Status, ParentId: rec.NextPageToken}})
	return err
}

// actOnPushHouseholdWorkflowsStatus runs the action registered for kind.
func actOnPushHouseholdWorkflowsStatus(ctx context.Context, kind string, rec pushHouseholdWorkflowsStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"partner-integration-integration": func(ctx context.Context) error {
			return pushHouseholdWorkflowsStatusPartnerIntegrationIntegration{client: partnerapiv1.NewPartnerIntegrationIntegrationServiceClient(conn)}.Forward(ctx, rec)
		},
		"broadcast": func(ctx context.Context) error {
			return pushHouseholdWorkflowsStatusBroadcast{client: broadcastsv1.NewBroadcastServiceClient(conn)}.Forward(ctx, rec)
		},
		"watchlist-validation": func(ctx context.Context) error {
			return pushHouseholdWorkflowsStatusWatchlistValidation{client: fraudv1.NewWatchlistValidationServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
