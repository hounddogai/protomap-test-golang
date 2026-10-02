package main

import (
	"context"
	"fmt"

	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushPartnerWebhookApprovalMessage reads acme.partnerapi.v1.PartnerWebhookApprovalService/CommentPartnerWebhookApproval and hands what it keeps to the sink of its kind.
func pushPartnerWebhookApprovalMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := partnerapiv1.NewPartnerWebhookApprovalServiceClient(conn)
	found, err := origin.CommentPartnerWebhookApproval(ctx, &partnerapiv1.CommentPartnerWebhookApprovalRequest{Reason: "main-push-partner-webhook-approval-message"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerWebhookApprovalService/CommentPartnerWebhookApproval: %w", err)
	}
	entry := pushPartnerWebhookApprovalMessageRecord{
		Message:          found.GetOutcome().GetMessage(),
		PartnerWebhookID: found.GetPartnerWebhook().GetPartnerWebhookId(),
	}
	sinks := map[string]pushPartnerWebhookApprovalMessageTarget{
		"collection-case":        pushPartnerWebhookApprovalMessageCollectionCase{client: collectionsv1.NewCollectionCaseServiceClient(conn)},
		"workspace":              pushPartnerWebhookApprovalMessageWorkspace{client: datahubv1.NewWorkspaceServiceClient(conn)},
		"partner-integration":    pushPartnerWebhookApprovalMessagePartnerIntegration{client: partnerapiv1.NewPartnerIntegrationServiceClient(conn)},
		"landing-page-reporting": pushPartnerWebhookApprovalMessageLandingPageReporting{client: storefrontv1.NewLandingPageReportingServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "workspace" {
			continue
		}
		if err := sink.Send(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// pushPartnerWebhookApprovalMessageTarget is where pushPartnerWebhookApprovalMessage hands each record.
type pushPartnerWebhookApprovalMessageTarget interface {
	Send(ctx context.Context, rec pushPartnerWebhookApprovalMessageRecord) error
}

// pushPartnerWebhookApprovalMessageRecord is what pushPartnerWebhookApprovalMessage keeps of each CommentPartnerWebhookApproval response.
type pushPartnerWebhookApprovalMessageRecord struct {
	Message          string
	PartnerWebhookID string
}

// pushPartnerWebhookApprovalMessageCollectionCase writes records to acme.collections.v1.CollectionCaseService.
type pushPartnerWebhookApprovalMessageCollectionCase struct {
	client collectionsv1.CollectionCaseServiceClient
}

func (s pushPartnerWebhookApprovalMessageCollectionCase) Send(ctx context.Context, rec pushPartnerWebhookApprovalMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetCollectionCase, &collectionsv1.GetCollectionCaseRequest{CollectionCaseId: rec.Message})
	return err
}

// pushPartnerWebhookApprovalMessageWorkspace writes records to acme.datahub.v1.WorkspaceService.
type pushPartnerWebhookApprovalMessageWorkspace struct {
	client datahubv1.WorkspaceServiceClient
}

func (s pushPartnerWebhookApprovalMessageWorkspace) Send(ctx context.Context, rec pushPartnerWebhookApprovalMessageRecord) error {
	_, err := s.client.CloneWorkspace(ctx, &datahubv1.CloneWorkspaceRequest{Workspace: &datahubv1.Workspace{WorkspaceId: rec.Message, Subject: rec.PartnerWebhookID}})
	return err
}

// pushPartnerWebhookApprovalMessagePartnerIntegration hands records to acme.partnerapi.v1.PartnerIntegrationService.
type pushPartnerWebhookApprovalMessagePartnerIntegration struct {
	client partnerapiv1.PartnerIntegrationServiceClient
}

func (s pushPartnerWebhookApprovalMessagePartnerIntegration) Send(ctx context.Context, rec pushPartnerWebhookApprovalMessageRecord) error {
	_, err := s.client.DeletePartnerIntegration(ctx, &partnerapiv1.DeletePartnerIntegrationRequest{Etag: rec.Message})
	return err
}

// pushPartnerWebhookApprovalMessageLandingPageReporting passes records to acme.storefront.v1.LandingPageReportingService.
type pushPartnerWebhookApprovalMessageLandingPageReporting struct {
	client storefrontv1.LandingPageReportingServiceClient
}

func (s pushPartnerWebhookApprovalMessageLandingPageReporting) Send(ctx context.Context, rec pushPartnerWebhookApprovalMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListLandingPageReports, &storefrontv1.ListLandingPageReportsRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}, Filter: &storefrontv1.ListLandingPageReportsRequest_Filter{Query: rec.PartnerWebhookID}})
	return err
}
