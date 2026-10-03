package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	lineagev1 "github.com/hounddogai/protomap-test-golang/gen/acme/lineage/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// routeWorkspacesStatus reads acme.datahub.v1.WorkspaceQueryService/SuggestWorkspaces and hands what it keeps to the sink of its kind.
func routeWorkspacesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := datahubv1.NewWorkspaceQueryServiceClient(conn)
	resp, err := source.SuggestWorkspaces(ctx, &datahubv1.SuggestWorkspacesRequest{OrderBy: "live-route-workspaces-status"})
	if err != nil {
		return fmt.Errorf("acme.datahub.v1.WorkspaceQueryService/SuggestWorkspaces: %w", err)
	}
	rec := routeWorkspacesStatusRecord{
		Status:  text.Normalize(resp.GetResult().GetStatus()),
		Message: resp.GetResult().GetMessage(),
	}
	sinks := map[string]routeWorkspacesStatusSink{
		"notification-query":       routeWorkspacesStatusNotificationQuery{client: notificationsv1.NewNotificationQueryServiceClient(conn)},
		"lineage-node-calculation": routeWorkspacesStatusLineageNodeCalculation{client: lineagev1.NewLineageNodeCalculationServiceClient(conn)},
		"policy-calculation":       routeWorkspacesStatusPolicyCalculation{client: insurancev1.NewPolicyCalculationServiceClient(conn)},
	}
	return routeRouteWorkspacesStatus(ctx, "notification-query", rec, sinks)
}

// routeWorkspacesStatusSink is where routeWorkspacesStatus hands each record.
type routeWorkspacesStatusSink interface {
	Send(ctx context.Context, rec routeWorkspacesStatusRecord) error
}

// routeWorkspacesStatusRecord is what routeWorkspacesStatus keeps of each SuggestWorkspaces response.
type routeWorkspacesStatusRecord struct {
	Status  string
	Message string
}

// routeWorkspacesStatusNotificationQuery passes records to acme.notifications.v1.NotificationQueryService.
type routeWorkspacesStatusNotificationQuery struct {
	client notificationsv1.NotificationQueryServiceClient
}

func (s routeWorkspacesStatusNotificationQuery) Send(ctx context.Context, rec routeWorkspacesStatusRecord) error {
	_, err := s.client.CountNotifications(ctx, &notificationsv1.CountNotificationsRequest{Filter: &notificationsv1.CountNotificationsRequest_Filter{Region: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// routeWorkspacesStatusLineageNodeCalculation writes records to acme.lineage.v1.LineageNodeCalculationService.
type routeWorkspacesStatusLineageNodeCalculation struct {
	client lineagev1.LineageNodeCalculationServiceClient
}

func (s routeWorkspacesStatusLineageNodeCalculation) Send(ctx context.Context, rec routeWorkspacesStatusRecord) error {
	_, err := s.client.RecalculateLineageNodes(ctx, &lineagev1.RecalculateLineageNodesRequest{LineageNode: &lineagev1.LineageNode{LineageNodeId: rec.Message}, LineageNodeId: rec.Status})
	return err
}

// routeWorkspacesStatusPolicyCalculation sends records to acme.insurance.v1.PolicyCalculationService.
type routeWorkspacesStatusPolicyCalculation struct {
	client insurancev1.PolicyCalculationServiceClient
}

func (s routeWorkspacesStatusPolicyCalculation) Send(ctx context.Context, rec routeWorkspacesStatusRecord) error {
	_, err := s.client.ExplainPolicyCalculation(ctx, &insurancev1.ExplainPolicyCalculationRequest{PolicyId: rec.Status, Policy: &insurancev1.Policy{CurrencyCode: rec.Message}})
	return err
}

// routeRouteWorkspacesStatus hands a record to the sink registered for kind.
func routeRouteWorkspacesStatus(ctx context.Context, kind string, rec routeWorkspacesStatusRecord, sinks map[string]routeWorkspacesStatusSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
