package main

import (
	"context"
	"fmt"

	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleRestockDecisionApprovalStatusName reads acme.returns.v1.RestockDecisionApprovalService/GetRestockDecisionApprovalStatus and hands what it keeps to the sink of its kind.
func settleRestockDecisionApprovalStatusName(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := returnsv1.NewRestockDecisionApprovalServiceClient(conn)
	found, err := reader.GetRestockDecisionApprovalStatus(ctx, &returnsv1.GetRestockDecisionApprovalStatusRequest{RestockDecisionId: "nightly-settle-restock-decision-approval-status-name"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.RestockDecisionApprovalService/GetRestockDecisionApprovalStatus: %w", err)
	}
	record := settleRestockDecisionApprovalStatusNameRecord{
		Name:              text.Normalize(found.GetRestockDecision().GetName()),
		Message:           found.GetResult().GetMessage(),
		RestockDecisionID: found.GetRestockDecision().GetRestockDecisionId(),
		Description:       text.Normalize(found.GetRestockDecision().GetDescription()),
	}
	sinks := []settleRestockDecisionApprovalStatusNameWriter{
		settleRestockDecisionApprovalStatusNameCollection{client: merchandisingv1.NewCollectionServiceClient(conn)},
		settleRestockDecisionApprovalStatusNameSynonymSync{client: searchv1.NewSynonymSyncServiceClient(conn)},
	}
	return sinks[0].Write(ctx, record)
}

// settleRestockDecisionApprovalStatusNameWriter is where settleRestockDecisionApprovalStatusName hands each record.
type settleRestockDecisionApprovalStatusNameWriter interface {
	Write(ctx context.Context, rec settleRestockDecisionApprovalStatusNameRecord) error
}

// settleRestockDecisionApprovalStatusNameRecord is what settleRestockDecisionApprovalStatusName keeps of each GetRestockDecisionApprovalStatus response.
type settleRestockDecisionApprovalStatusNameRecord struct {
	Name              string
	Message           string
	RestockDecisionID string
	Description       string
}

// settleRestockDecisionApprovalStatusNameCollection passes records to acme.merchandising.v1.CollectionService.
type settleRestockDecisionApprovalStatusNameCollection struct {
	client merchandisingv1.CollectionServiceClient
}

func (s settleRestockDecisionApprovalStatusNameCollection) Write(ctx context.Context, rec settleRestockDecisionApprovalStatusNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.UpdateCollection, &merchandisingv1.UpdateCollectionRequest{Collection: &merchandisingv1.Collection{Name: rec.Message}})
	return err
}

// settleRestockDecisionApprovalStatusNameSynonymSync hands records to acme.search.v1.SynonymSyncService.
type settleRestockDecisionApprovalStatusNameSynonymSync struct {
	client searchv1.SynonymSyncServiceClient
}

func (s settleRestockDecisionApprovalStatusNameSynonymSync) Write(ctx context.Context, rec settleRestockDecisionApprovalStatusNameRecord) error {
	_, err := s.client.GetSynonymSyncState(ctx, &searchv1.GetSynonymSyncStateRequest{SynonymId: rec.RestockDecisionID})
	return err
}
