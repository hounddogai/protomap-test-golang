package main

import (
	"context"
	"fmt"

	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replaySynonymVersionID reads acme.search.v1.SynonymHistoryService/GetSynonymVersion and hands what it keeps to acme.storefront.v1.ShopperViewWorkflowService.
func replaySynonymVersionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := searchv1.NewSynonymHistoryServiceClient(conn)
	found, err := origin.GetSynonymVersion(ctx, &searchv1.GetSynonymVersionRequest{SynonymId: "current-replay-synonym-version-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SynonymHistoryService/GetSynonymVersion: %w", err)
	}
	row := replaySynonymVersionIDRecord{
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		SynonymID:     found.GetSynonym().GetSynonymId(),
		Name:          found.GetSynonym().GetName(),
	}
	return replaySynonymVersionIDShopperViewWorkflow{client: storefrontv1.NewShopperViewWorkflowServiceClient(conn)}.Forward(ctx, row)
}

// replaySynonymVersionIDRecord is what replaySynonymVersionID keeps of each GetSynonymVersion response.
type replaySynonymVersionIDRecord struct {
	CorrelationID string
	SynonymID     string
	Name          string
}

// replaySynonymVersionIDShopperViewWorkflow writes records to acme.storefront.v1.ShopperViewWorkflowService.
type replaySynonymVersionIDShopperViewWorkflow struct {
	client storefrontv1.ShopperViewWorkflowServiceClient
}

func (s replaySynonymVersionIDShopperViewWorkflow) Forward(ctx context.Context, rec replaySynonymVersionIDRecord) error {
	_, err := s.client.PauseShopperViewWorkflow(ctx, &storefrontv1.PauseShopperViewWorkflowRequest{ShopperView: &storefrontv1.ShopperView{Code: rec.Name, ShopperViewId: rec.CorrelationID}, Details: &storefrontv1.PauseShopperViewWorkflowRequest_Details{InitiatedBy: rec.SynonymID}})
	return err
}
