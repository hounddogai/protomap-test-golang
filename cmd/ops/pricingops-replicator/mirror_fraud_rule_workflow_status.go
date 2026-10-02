package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorFraudRuleWorkflowStatus reads acme.fraud.v1.FraudRuleWorkflowService/AdvanceFraudRuleWorkflow and hands what it keeps to the sink of its kind.
func mirrorFraudRuleWorkflowStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := fraudv1.NewFraudRuleWorkflowServiceClient(conn)
	resp, err := origin.AdvanceFraudRuleWorkflow(ctx, &fraudv1.AdvanceFraudRuleWorkflowRequest{FraudRuleId: "live-mirror-fraud-rule-workflow-status"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.FraudRuleWorkflowService/AdvanceFraudRuleWorkflow: %w", err)
	}
	entry := mirrorFraudRuleWorkflowStatusRecord{
		Status:      resp.GetResult().GetStatus(),
		ReferenceID: text.Normalize(resp.GetOutcome().GetReferenceId()),
	}
	return actOnMirrorFraudRuleWorkflowStatus(ctx, "delivery-query", entry, conn)
}

// mirrorFraudRuleWorkflowStatusSink is where mirrorFraudRuleWorkflowStatus hands each record.
type mirrorFraudRuleWorkflowStatusSink interface {
	Forward(ctx context.Context, rec mirrorFraudRuleWorkflowStatusRecord) error
}

// mirrorFraudRuleWorkflowStatusRecord is what mirrorFraudRuleWorkflowStatus keeps of each AdvanceFraudRuleWorkflow response.
type mirrorFraudRuleWorkflowStatusRecord struct {
	Status      string
	ReferenceID string
}

// mirrorFraudRuleWorkflowStatusOrderAmendmentLifecycle writes records to acme.orders.v1.OrderAmendmentLifecycleService.
type mirrorFraudRuleWorkflowStatusOrderAmendmentLifecycle struct {
	client ordersv1.OrderAmendmentLifecycleServiceClient
}

func (s mirrorFraudRuleWorkflowStatusOrderAmendmentLifecycle) Forward(ctx context.Context, rec mirrorFraudRuleWorkflowStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReinstateOrderAmendment, &ordersv1.ReinstateOrderAmendmentRequest{Details: &ordersv1.ReinstateOrderAmendmentRequest_Details{ReasonCode: rec.Status}, Reason: rec.ReferenceID})
	return err
}

// mirrorFraudRuleWorkflowStatusReturnRequestQuery hands records to acme.returns.v1.ReturnRequestQueryService.
type mirrorFraudRuleWorkflowStatusReturnRequestQuery struct {
	client returnsv1.ReturnRequestQueryServiceClient
}

func (s mirrorFraudRuleWorkflowStatusReturnRequestQuery) Forward(ctx context.Context, rec mirrorFraudRuleWorkflowStatusRecord) error {
	_, err := s.client.LookupReturnRequest(ctx, &returnsv1.LookupReturnRequestRequest{ReturnRequestId: rec.ReferenceID})
	return err
}

// mirrorFraudRuleWorkflowStatusPartnerWebhookWorkflow sends records to acme.partnerapi.v1.PartnerWebhookWorkflowService.
type mirrorFraudRuleWorkflowStatusPartnerWebhookWorkflow struct {
	client partnerapiv1.PartnerWebhookWorkflowServiceClient
}

func (s mirrorFraudRuleWorkflowStatusPartnerWebhookWorkflow) Forward(ctx context.Context, rec mirrorFraudRuleWorkflowStatusRecord) error {
	_, err := s.client.PausePartnerWebhookWorkflow(ctx, &partnerapiv1.PausePartnerWebhookWorkflowRequest{PartnerWebhook: &partnerapiv1.PartnerWebhook{Source: rec.Status, PartnerWebhookId: rec.ReferenceID}})
	return err
}

// mirrorFraudRuleWorkflowStatusDeliveryQuery writes records to acme.deliveries.v1.DeliveryQueryService.
type mirrorFraudRuleWorkflowStatusDeliveryQuery struct {
	client deliveriesv1.DeliveryQueryServiceClient
}

func (s mirrorFraudRuleWorkflowStatusDeliveryQuery) Forward(ctx context.Context, rec mirrorFraudRuleWorkflowStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuggestDeliveries, &deliveriesv1.SuggestDeliveriesRequest{Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}

// actOnMirrorFraudRuleWorkflowStatus runs the action registered for kind.
func actOnMirrorFraudRuleWorkflowStatus(ctx context.Context, kind string, rec mirrorFraudRuleWorkflowStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"order-amendment-lifecycle": func(ctx context.Context) error {
			return mirrorFraudRuleWorkflowStatusOrderAmendmentLifecycle{client: ordersv1.NewOrderAmendmentLifecycleServiceClient(conn)}.Forward(ctx, rec)
		},
		"return-request-query": func(ctx context.Context) error {
			return mirrorFraudRuleWorkflowStatusReturnRequestQuery{client: returnsv1.NewReturnRequestQueryServiceClient(conn)}.Forward(ctx, rec)
		},
		"partner-webhook-workflow": func(ctx context.Context) error {
			return mirrorFraudRuleWorkflowStatusPartnerWebhookWorkflow{client: partnerapiv1.NewPartnerWebhookWorkflowServiceClient(conn)}.Forward(ctx, rec)
		},
		"delivery-query": func(ctx context.Context) error {
			return mirrorFraudRuleWorkflowStatusDeliveryQuery{client: deliveriesv1.NewDeliveryQueryServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
