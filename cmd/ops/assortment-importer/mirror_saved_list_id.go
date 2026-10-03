package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	prescriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/prescriptions/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorSavedListID reads acme.cart.v1.SavedListCalculationService/CalculateSavedList and hands what it keeps to the sink of its kind.
func mirrorSavedListID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := cartv1.NewSavedListCalculationServiceClient(conn)
	got, err := source.CalculateSavedList(ctx, &cartv1.CalculateSavedListRequest{Reason: "default-mirror-saved-list-id"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.SavedListCalculationService/CalculateSavedList: %w", err)
	}
	row := mirrorSavedListIDRecord{
		SavedListID: got.GetSavedList().GetSavedListId(),
		Number:      text.Normalize(got.GetSavedList().GetNumber()),
		Message:     got.GetResult().GetMessage(),
	}
	sinks := []mirrorSavedListIDDestination{
		mirrorSavedListIDPrescriptionQuery{client: prescriptionsv1.NewPrescriptionQueryServiceClient(conn)},
		mirrorSavedListIDFeatureFlagQuery{client: featureflagsv1.NewFeatureFlagQueryServiceClient(conn)},
		mirrorSavedListIDSearchIndexQuery{client: searchv1.NewSearchIndexQueryServiceClient(conn)},
	}
	return sinks[0].Write(ctx, row)
}

// mirrorSavedListIDDestination is where mirrorSavedListID hands each record.
type mirrorSavedListIDDestination interface {
	Write(ctx context.Context, rec mirrorSavedListIDRecord) error
}

// mirrorSavedListIDRecord is what mirrorSavedListID keeps of each CalculateSavedList response.
type mirrorSavedListIDRecord struct {
	SavedListID string
	Number      string
	Message     string
}

// mirrorSavedListIDPrescriptionQuery sends records to acme.prescriptions.v1.PrescriptionQueryService.
type mirrorSavedListIDPrescriptionQuery struct {
	client prescriptionsv1.PrescriptionQueryServiceClient
}

func (s mirrorSavedListIDPrescriptionQuery) Write(ctx context.Context, rec mirrorSavedListIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuggestPrescriptions, &prescriptionsv1.SuggestPrescriptionsRequest{Filter: &prescriptionsv1.SuggestPrescriptionsRequest_Filter{OwnerId: rec.Number, Query: rec.SavedListID}})
	return err
}

// mirrorSavedListIDFeatureFlagQuery hands records to acme.featureflags.v1.FeatureFlagQueryService.
type mirrorSavedListIDFeatureFlagQuery struct {
	client featureflagsv1.FeatureFlagQueryServiceClient
}

func (s mirrorSavedListIDFeatureFlagQuery) Write(ctx context.Context, rec mirrorSavedListIDRecord) error {
	_, err := s.client.SummarizeFeatureFlags(ctx, &featureflagsv1.SummarizeFeatureFlagsRequest{Details: &featureflagsv1.SummarizeFeatureFlagsRequest_Details{Cron: rec.SavedListID, Format: rec.Number}})
	return err
}

// mirrorSavedListIDSearchIndexQuery sends records to acme.search.v1.SearchIndexQueryService.
type mirrorSavedListIDSearchIndexQuery struct {
	client searchv1.SearchIndexQueryServiceClient
}

func (s mirrorSavedListIDSearchIndexQuery) Write(ctx context.Context, rec mirrorSavedListIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CountSearchIndexes, &searchv1.CountSearchIndexesRequest{Filter: &searchv1.CountSearchIndexesRequest_Filter{Region: rec.Number, Query: rec.Message}})
	return err
}
