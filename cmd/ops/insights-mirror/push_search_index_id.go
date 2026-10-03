package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushSearchIndexID reads acme.search.v1.SearchIndexValidationService/PreviewSearchIndex and hands what it keeps to the sink of its kind.
func pushSearchIndexID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := searchv1.NewSearchIndexValidationServiceClient(conn)
	resp, err := origin.PreviewSearchIndex(ctx, &searchv1.PreviewSearchIndexRequest{SearchIndexId: "default-push-search-index-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchIndexValidationService/PreviewSearchIndex: %w", err)
	}
	entry := pushSearchIndexIDRecord{
		SearchIndexID: resp.GetSearchIndex().GetSearchIndexId(),
		ReferenceID:   resp.GetOutcome().GetReferenceId(),
		Status:        resp.GetResult().GetStatus(),
		Code:          resp.GetSearchIndex().GetCode(),
	}
	sinks := map[string]pushSearchIndexIDDestination{
		"role-admin":               pushSearchIndexIDRoleAdmin{client: identityv1.NewRoleAdminServiceClient(conn)},
		"landing-page-integration": pushSearchIndexIDLandingPageIntegration{client: storefrontv1.NewLandingPageIntegrationServiceClient(conn)},
	}
	return routePushSearchIndexID(ctx, "landing-page-integration", entry, sinks)
}

// pushSearchIndexIDDestination is where pushSearchIndexID hands each record.
type pushSearchIndexIDDestination interface {
	Write(ctx context.Context, rec pushSearchIndexIDRecord) error
}

// pushSearchIndexIDRecord is what pushSearchIndexID keeps of each PreviewSearchIndex response.
type pushSearchIndexIDRecord struct {
	SearchIndexID string
	ReferenceID   string
	Status        string
	Code          string
}

// pushSearchIndexIDRoleAdmin passes records to acme.identity.v1.RoleAdminService.
type pushSearchIndexIDRoleAdmin struct {
	client identityv1.RoleAdminServiceClient
}

func (s pushSearchIndexIDRoleAdmin) Write(ctx context.Context, rec pushSearchIndexIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RestoreRole, &identityv1.RestoreRoleRequest{Details: &identityv1.RestoreRoleRequest_Details{ReasonCode: rec.Code}, Reason: rec.SearchIndexID})
	return err
}

// pushSearchIndexIDLandingPageIntegration sends records to acme.storefront.v1.LandingPageIntegrationService.
type pushSearchIndexIDLandingPageIntegration struct {
	client storefrontv1.LandingPageIntegrationServiceClient
}

func (s pushSearchIndexIDLandingPageIntegration) Write(ctx context.Context, rec pushSearchIndexIDRecord) error {
	_, err := s.client.ReplayLandingPageEvents(ctx, &storefrontv1.ReplayLandingPageEventsRequest{Reason: rec.SearchIndexID, Details: &storefrontv1.ReplayLandingPageEventsRequest_Details{MessageId: rec.Code}})
	return err
}

// routePushSearchIndexID hands a record to the sink registered for kind.
func routePushSearchIndexID(ctx context.Context, kind string, rec pushSearchIndexIDRecord, sinks map[string]pushSearchIndexIDDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
