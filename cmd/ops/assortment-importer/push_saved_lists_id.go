package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushSavedListsID reads acme.cart.v1.SavedListQueryService/BrowseSavedLists and hands what it keeps to the sink of its kind.
func pushSavedListsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := cartv1.NewSavedListQueryServiceClient(conn)
	resp, err := origin.BrowseSavedLists(ctx, &cartv1.BrowseSavedListsRequest{OrderBy: "primary-push-saved-lists-id"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.SavedListQueryService/BrowseSavedLists: %w", err)
	}
	rec := pushSavedListsIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Message:       resp.GetResult().GetMessage(),
		NextPageToken: text.Normalize(resp.GetPageInfo().GetNextPageToken()),
		Status:        resp.GetResult().GetStatus(),
	}
	return actOnPushSavedListsID(ctx, "dispute-sync", rec, conn)
}

// pushSavedListsIDTarget is where pushSavedListsID hands each record.
type pushSavedListsIDTarget interface {
	Forward(ctx context.Context, rec pushSavedListsIDRecord) error
}

// pushSavedListsIDRecord is what pushSavedListsID keeps of each BrowseSavedLists response.
type pushSavedListsIDRecord struct {
	CorrelationID string
	Message       string
	NextPageToken string
	Status        string
}

// pushSavedListsIDCollectionWorkflow sends records to acme.merchandising.v1.CollectionWorkflowService.
type pushSavedListsIDCollectionWorkflow struct {
	client merchandisingv1.CollectionWorkflowServiceClient
}

func (s pushSavedListsIDCollectionWorkflow) Forward(ctx context.Context, rec pushSavedListsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.AdvanceCollectionWorkflow, &merchandisingv1.AdvanceCollectionWorkflowRequest{Collection: &merchandisingv1.Collection{Name: rec.Message}, Details: &merchandisingv1.AdvanceCollectionWorkflowRequest_Details{InitiatedBy: rec.CorrelationID, Step: rec.NextPageToken}})
	return err
}

// pushSavedListsIDDisputeSync passes records to acme.payments.v1.DisputeSyncService.
type pushSavedListsIDDisputeSync struct {
	client paymentsv1.DisputeSyncServiceClient
}

func (s pushSavedListsIDDisputeSync) Forward(ctx context.Context, rec pushSavedListsIDRecord) error {
	_, err := s.client.ListDisputeConflicts(ctx, &paymentsv1.ListDisputeConflictsRequest{Filter: &paymentsv1.ListDisputeConflictsRequest_Filter{OwnerId: rec.NextPageToken}})
	return err
}

// actOnPushSavedListsID runs the action registered for kind.
func actOnPushSavedListsID(ctx context.Context, kind string, rec pushSavedListsIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"collection-workflow": func(ctx context.Context) error {
			return pushSavedListsIDCollectionWorkflow{client: merchandisingv1.NewCollectionWorkflowServiceClient(conn)}.Forward(ctx, rec)
		},
		"dispute-sync": func(ctx context.Context) error {
			return pushSavedListsIDDisputeSync{client: paymentsv1.NewDisputeSyncServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
