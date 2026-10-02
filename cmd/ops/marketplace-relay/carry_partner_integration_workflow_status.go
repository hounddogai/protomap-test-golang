package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryPartnerIntegrationWorkflowStatus reads acme.partnerapi.v1.PartnerIntegrationWorkflowService/InspectPartnerIntegrationWorkflow and hands what it keeps to the sink of its kind.
func carryPartnerIntegrationWorkflowStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := partnerapiv1.NewPartnerIntegrationWorkflowServiceClient(conn)
	reply, err := origin.InspectPartnerIntegrationWorkflow(ctx, &partnerapiv1.InspectPartnerIntegrationWorkflowRequest{PartnerIntegrationId: "nightly-carry-partner-integration-workflow-status"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerIntegrationWorkflowService/InspectPartnerIntegrationWorkflow: %w", err)
	}
	entry := carryPartnerIntegrationWorkflowStatusRecord{
		Status:               reply.GetResult().GetStatus(),
		PartnerIntegrationID: reply.GetPartnerIntegration().GetPartnerIntegrationId(),
	}
	sinks := map[string]carryPartnerIntegrationWorkflowStatusDestination{
		"subscription-plan-workflow": carryPartnerIntegrationWorkflowStatusSubscriptionPlanWorkflow{client: subscriptionsv1.NewSubscriptionPlanWorkflowServiceClient(conn)},
		"cart-rule-validation":       carryPartnerIntegrationWorkflowStatusCartRuleValidation{client: cartv1.NewCartRuleValidationServiceClient(conn)},
		"notification-query":         carryPartnerIntegrationWorkflowStatusNotificationQuery{client: notificationsv1.NewNotificationQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "cart-rule-validation" {
			continue
		}
		if err := sink.Send(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// carryPartnerIntegrationWorkflowStatusDestination is where carryPartnerIntegrationWorkflowStatus hands each record.
type carryPartnerIntegrationWorkflowStatusDestination interface {
	Send(ctx context.Context, rec carryPartnerIntegrationWorkflowStatusRecord) error
}

// carryPartnerIntegrationWorkflowStatusRecord is what carryPartnerIntegrationWorkflowStatus keeps of each InspectPartnerIntegrationWorkflow response.
type carryPartnerIntegrationWorkflowStatusRecord struct {
	Status               string
	PartnerIntegrationID string
}

// carryPartnerIntegrationWorkflowStatusSubscriptionPlanWorkflow writes records to acme.subscriptions.v1.SubscriptionPlanWorkflowService.
type carryPartnerIntegrationWorkflowStatusSubscriptionPlanWorkflow struct {
	client subscriptionsv1.SubscriptionPlanWorkflowServiceClient
}

func (s carryPartnerIntegrationWorkflowStatusSubscriptionPlanWorkflow) Send(ctx context.Context, rec carryPartnerIntegrationWorkflowStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.AdvanceSubscriptionPlanWorkflow, &subscriptionsv1.AdvanceSubscriptionPlanWorkflowRequest{Details: &subscriptionsv1.AdvanceSubscriptionPlanWorkflowRequest_Details{Step: rec.PartnerIntegrationID}})
	return err
}

// carryPartnerIntegrationWorkflowStatusCartRuleValidation hands records to acme.cart.v1.CartRuleValidationService.
type carryPartnerIntegrationWorkflowStatusCartRuleValidation struct {
	client cartv1.CartRuleValidationServiceClient
}

func (s carryPartnerIntegrationWorkflowStatusCartRuleValidation) Send(ctx context.Context, rec carryPartnerIntegrationWorkflowStatusRecord) error {
	_, err := s.client.LintCartRules(ctx, &cartv1.LintCartRulesRequest{Details: &cartv1.LintCartRulesRequest_Details{Locale: rec.Status}, CartRule: &cartv1.CartRule{Description: rec.PartnerIntegrationID}})
	return err
}

// carryPartnerIntegrationWorkflowStatusNotificationQuery writes records to acme.notifications.v1.NotificationQueryService.
type carryPartnerIntegrationWorkflowStatusNotificationQuery struct {
	client notificationsv1.NotificationQueryServiceClient
}

func (s carryPartnerIntegrationWorkflowStatusNotificationQuery) Send(ctx context.Context, rec carryPartnerIntegrationWorkflowStatusRecord) error {
	_, err := s.client.PeekNotification(ctx, &notificationsv1.PeekNotificationRequest{NotificationId: rec.PartnerIntegrationID})
	return err
}
