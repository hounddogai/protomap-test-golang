package main

import (
	"context"
	"fmt"

	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryBuildingOptionsID reads acme.workplaces.v1.BuildingCalculationService/CompareBuildingOptions and hands what it keeps to the sink of its kind.
func carryBuildingOptionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := workplacesv1.NewBuildingCalculationServiceClient(conn)
	found, err := origin.CompareBuildingOptions(ctx, &workplacesv1.CompareBuildingOptionsRequest{Reason: "default-carry-building-options-id"})
	if err != nil {
		return fmt.Errorf("acme.workplaces.v1.BuildingCalculationService/CompareBuildingOptions: %w", err)
	}
	record := carryBuildingOptionsIDRecord{
		ParentID: found.GetBuilding().GetParentId(),
		Status:   text.Normalize(found.GetResult().GetStatus()),
	}
	sinks := []carryBuildingOptionsIDDestination{
		carryBuildingOptionsIDRewardLifecycle{client: loyaltyv1.NewRewardLifecycleServiceClient(conn)},
		carryBuildingOptionsIDSearchIndexExport{client: searchv1.NewSearchIndexExportServiceClient(conn)},
		carryBuildingOptionsIDSellerScorecardCalculation{client: sellersv1.NewSellerScorecardCalculationServiceClient(conn)},
	}
	return sinks[0].Apply(ctx, record)
}

// carryBuildingOptionsIDDestination is where carryBuildingOptionsID hands each record.
type carryBuildingOptionsIDDestination interface {
	Apply(ctx context.Context, rec carryBuildingOptionsIDRecord) error
}

// carryBuildingOptionsIDRecord is what carryBuildingOptionsID keeps of each CompareBuildingOptions response.
type carryBuildingOptionsIDRecord struct {
	ParentID string
	Status   string
}

// carryBuildingOptionsIDRewardLifecycle hands records to acme.loyalty.v1.RewardLifecycleService.
type carryBuildingOptionsIDRewardLifecycle struct {
	client loyaltyv1.RewardLifecycleServiceClient
}

func (s carryBuildingOptionsIDRewardLifecycle) Apply(ctx context.Context, rec carryBuildingOptionsIDRecord) error {
	_, err := s.client.TerminateReward(ctx, &loyaltyv1.TerminateRewardRequest{Reason: rec.Status, Details: &loyaltyv1.TerminateRewardRequest_Details{ReasonCode: rec.ParentID}})
	return err
}

// carryBuildingOptionsIDSearchIndexExport passes records to acme.search.v1.SearchIndexExportService.
type carryBuildingOptionsIDSearchIndexExport struct {
	client searchv1.SearchIndexExportServiceClient
}

func (s carryBuildingOptionsIDSearchIndexExport) Apply(ctx context.Context, rec carryBuildingOptionsIDRecord) error {
	_, err := s.client.CancelSearchIndexExport(ctx, &searchv1.CancelSearchIndexExportRequest{SearchIndexId: rec.Status, Details: &searchv1.CancelSearchIndexExportRequest_Details{ReasonCode: rec.ParentID}})
	return err
}

// carryBuildingOptionsIDSellerScorecardCalculation sends records to acme.sellers.v1.SellerScorecardCalculationService.
type carryBuildingOptionsIDSellerScorecardCalculation struct {
	client sellersv1.SellerScorecardCalculationServiceClient
}

func (s carryBuildingOptionsIDSellerScorecardCalculation) Apply(ctx context.Context, rec carryBuildingOptionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CompareSellerScorecardOptions, &sellersv1.CompareSellerScorecardOptionsRequest{Details: &sellersv1.CompareSellerScorecardOptionsRequest_Details{CurrencyCode: rec.Status}, SellerScorecard: &sellersv1.SellerScorecard{Notes: rec.ParentID}})
	return err
}
