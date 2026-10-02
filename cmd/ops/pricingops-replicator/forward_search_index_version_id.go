package main

import (
	"context"
	"fmt"

	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardSearchIndexVersionID reads acme.search.v1.SearchIndexHistoryService/AnnotateSearchIndexVersion and hands what it keeps to the sink of its kind.
func forwardSearchIndexVersionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := searchv1.NewSearchIndexHistoryServiceClient(conn)
	found, err := origin.AnnotateSearchIndexVersion(ctx, &searchv1.AnnotateSearchIndexVersionRequest{Reason: "current-forward-search-index-version-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchIndexHistoryService/AnnotateSearchIndexVersion: %w", err)
	}
	record := forwardSearchIndexVersionIDRecord{
		SearchIndexID: found.GetSearchIndex().GetSearchIndexId(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Code:          text.Normalize(found.GetSearchIndex().GetCode()),
	}
	sinks := map[string]forwardSearchIndexVersionIDDestination{
		"loyalty-member-approval": forwardSearchIndexVersionIDLoyaltyMemberApproval{client: loyaltyv1.NewLoyaltyMemberApprovalServiceClient(conn)},
		"audience-query":          forwardSearchIndexVersionIDAudienceQuery{client: audiencesv1.NewAudienceQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "loyalty-member-approval" {
			continue
		}
		if err := sink.Forward(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// forwardSearchIndexVersionIDDestination is where forwardSearchIndexVersionID hands each record.
type forwardSearchIndexVersionIDDestination interface {
	Forward(ctx context.Context, rec forwardSearchIndexVersionIDRecord) error
}

// forwardSearchIndexVersionIDRecord is what forwardSearchIndexVersionID keeps of each AnnotateSearchIndexVersion response.
type forwardSearchIndexVersionIDRecord struct {
	SearchIndexID string
	CorrelationID string
	Code          string
}

// forwardSearchIndexVersionIDLoyaltyMemberApproval writes records to acme.loyalty.v1.LoyaltyMemberApprovalService.
type forwardSearchIndexVersionIDLoyaltyMemberApproval struct {
	client loyaltyv1.LoyaltyMemberApprovalServiceClient
}

func (s forwardSearchIndexVersionIDLoyaltyMemberApproval) Forward(ctx context.Context, rec forwardSearchIndexVersionIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecallLoyaltyMember, &loyaltyv1.RecallLoyaltyMemberRequest{LoyaltyMember: &loyaltyv1.LoyaltyMember{LoyaltyMemberId: rec.CorrelationID}, Details: &loyaltyv1.RecallLoyaltyMemberRequest_Details{ApproverEmail: rec.SearchIndexID}})
	return err
}

// forwardSearchIndexVersionIDAudienceQuery writes records to acme.audiences.v1.AudienceQueryService.
type forwardSearchIndexVersionIDAudienceQuery struct {
	client audiencesv1.AudienceQueryServiceClient
}

func (s forwardSearchIndexVersionIDAudienceQuery) Forward(ctx context.Context, rec forwardSearchIndexVersionIDRecord) error {
	_, err := s.client.LookupAudience(ctx, &audiencesv1.LookupAudienceRequest{AudienceId: rec.SearchIndexID})
	return err
}
