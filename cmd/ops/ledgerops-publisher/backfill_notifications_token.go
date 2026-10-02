package main

import (
	"context"
	"fmt"

	lineagev1 "github.com/hounddogai/protomap-test-golang/gen/acme/lineage/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillNotificationsToken reads acme.notifications.v1.NotificationService/ListNotifications and hands what it keeps to the sink of its kind.
func backfillNotificationsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := notificationsv1.NewNotificationServiceClient(conn)
	got, err := upstream.ListNotifications(ctx, &notificationsv1.ListNotificationsRequest{OrderBy: "primary-backfill-notifications-token"})
	if err != nil {
		return fmt.Errorf("acme.notifications.v1.NotificationService/ListNotifications: %w", err)
	}
	rec := backfillNotificationsTokenRecord{
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		Status:        got.GetResult().GetStatus(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	sinks := []backfillNotificationsTokenDestination{
		backfillNotificationsTokenLineageNode{client: lineagev1.NewLineageNodeServiceClient(conn)},
		backfillNotificationsTokenPartnerWebhookWorkflow{client: partnerapiv1.NewPartnerWebhookWorkflowServiceClient(conn)},
		backfillNotificationsTokenManifestValidation{client: shippingv1.NewManifestValidationServiceClient(conn)},
	}
	return sinks[1].Write(ctx, rec)
}

// backfillNotificationsTokenDestination is where backfillNotificationsToken hands each record.
type backfillNotificationsTokenDestination interface {
	Write(ctx context.Context, rec backfillNotificationsTokenRecord) error
}

// backfillNotificationsTokenRecord is what backfillNotificationsToken keeps of each ListNotifications response.
type backfillNotificationsTokenRecord struct {
	NextPageToken string
	Message       string
	Status        string
	CorrelationID string
}

// backfillNotificationsTokenLineageNode writes records to acme.lineage.v1.LineageNodeService.
type backfillNotificationsTokenLineageNode struct {
	client lineagev1.LineageNodeServiceClient
}

func (s backfillNotificationsTokenLineageNode) Write(ctx context.Context, rec backfillNotificationsTokenRecord) error {
	_, err := s.client.UpdateLineageNode(ctx, &lineagev1.UpdateLineageNodeRequest{LineageNode: &lineagev1.LineageNode{ParentId: rec.Message, LineageNodeId: rec.Status, Name: rec.NextPageToken}})
	return err
}

// backfillNotificationsTokenPartnerWebhookWorkflow writes records to acme.partnerapi.v1.PartnerWebhookWorkflowService.
type backfillNotificationsTokenPartnerWebhookWorkflow struct {
	client partnerapiv1.PartnerWebhookWorkflowServiceClient
}

func (s backfillNotificationsTokenPartnerWebhookWorkflow) Write(ctx context.Context, rec backfillNotificationsTokenRecord) error {
	_, err := s.client.RetryPartnerWebhookWorkflow(ctx, &partnerapiv1.RetryPartnerWebhookWorkflowRequest{Details: &partnerapiv1.RetryPartnerWebhookWorkflowRequest_Details{InitiatedBy: rec.CorrelationID}})
	return err
}

// backfillNotificationsTokenManifestValidation writes records to acme.shipping.v1.ManifestValidationService.
type backfillNotificationsTokenManifestValidation struct {
	client shippingv1.ManifestValidationServiceClient
}

func (s backfillNotificationsTokenManifestValidation) Write(ctx context.Context, rec backfillNotificationsTokenRecord) error {
	_, err := s.client.GetManifestRules(ctx, &shippingv1.GetManifestRulesRequest{ManifestId: rec.Status})
	return err
}
