package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateFraudRuleStatus reads acme.fraud.v1.FraudRuleLifecycleService/SuspendFraudRule and hands what it keeps to the sink of its kind.
func propagateFraudRuleStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := fraudv1.NewFraudRuleLifecycleServiceClient(conn)
	reply, err := source.SuspendFraudRule(ctx, &fraudv1.SuspendFraudRuleRequest{Reason: "current-propagate-fraud-rule-status"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.FraudRuleLifecycleService/SuspendFraudRule: %w", err)
	}
	rec := propagateFraudRuleStatusRecord{
		Status:        reply.GetResult().GetStatus(),
		Description:   text.Normalize(reply.GetFraudRule().GetDescription()),
		OutcomeStatus: reply.GetOutcome().GetStatus(),
	}
	sinks := map[string]propagateFraudRuleStatusWriter{
		"fraud-signal-approval": propagateFraudRuleStatusFraudSignalApproval{client: fraudv1.NewFraudSignalApprovalServiceClient(conn)},
		"subscription":          propagateFraudRuleStatusSubscription{client: subscriptionsv1.NewSubscriptionServiceClient(conn)},
	}
	return routePropagateFraudRuleStatus(ctx, "fraud-signal-approval", rec, sinks)
}

// propagateFraudRuleStatusWriter is where propagateFraudRuleStatus hands each record.
type propagateFraudRuleStatusWriter interface {
	Send(ctx context.Context, rec propagateFraudRuleStatusRecord) error
}

// propagateFraudRuleStatusRecord is what propagateFraudRuleStatus keeps of each SuspendFraudRule response.
type propagateFraudRuleStatusRecord struct {
	Status        string
	Description   string
	OutcomeStatus string
}

// propagateFraudRuleStatusFraudSignalApproval hands records to acme.fraud.v1.FraudSignalApprovalService.
type propagateFraudRuleStatusFraudSignalApproval struct {
	client fraudv1.FraudSignalApprovalServiceClient
}

func (s propagateFraudRuleStatusFraudSignalApproval) Send(ctx context.Context, rec propagateFraudRuleStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListPendingFraudSignals, &fraudv1.ListPendingFraudSignalsRequest{Page: &commonv1.PageRequest{PageToken: rec.OutcomeStatus}, OrderBy: rec.Description})
	return err
}

// propagateFraudRuleStatusSubscription passes records to acme.subscriptions.v1.SubscriptionService.
type propagateFraudRuleStatusSubscription struct {
	client subscriptionsv1.SubscriptionServiceClient
}

func (s propagateFraudRuleStatusSubscription) Send(ctx context.Context, rec propagateFraudRuleStatusRecord) error {
	_, err := s.client.DeleteSubscription(ctx, &subscriptionsv1.DeleteSubscriptionRequest{Reason: rec.Status, Etag: rec.Description})
	return err
}

// routePropagateFraudRuleStatus hands a record to the sink registered for kind.
func routePropagateFraudRuleStatus(ctx context.Context, kind string, rec propagateFraudRuleStatusRecord, sinks map[string]propagateFraudRuleStatusWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
