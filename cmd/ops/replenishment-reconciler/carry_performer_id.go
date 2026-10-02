package main

import (
	"context"
	"fmt"
	"log/slog"

	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	messagingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/messaging/v1"
	performersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/performers/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryPerformerID reads acme.performers.v1.PerformerService/UpdatePerformer and hands what it keeps to the sink of its kind.
func carryPerformerID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := performersv1.NewPerformerServiceClient(conn)
	got, err := upstream.UpdatePerformer(ctx, &performersv1.UpdatePerformerRequest{})
	if err != nil {
		return fmt.Errorf("acme.performers.v1.PerformerService/UpdatePerformer: %w", err)
	}
	entry := carryPerformerIDRecord{
		PerformerID: text.Normalize(got.GetPerformer().GetPerformerId()),
		Status:      got.GetResult().GetStatus(),
	}
	return dispatchCarryPerformerID(ctx, "conversation-calculation", entry, conn)
}

// carryPerformerIDTarget is where carryPerformerID hands each record.
type carryPerformerIDTarget interface {
	Forward(ctx context.Context, rec carryPerformerIDRecord) error
}

// carryPerformerIDRecord is what carryPerformerID keeps of each UpdatePerformer response.
type carryPerformerIDRecord struct {
	PerformerID string
	Status      string
}

// carryPerformerIDPolicy writes records to acme.insurance.v1.PolicyService.
type carryPerformerIDPolicy struct {
	client insurancev1.PolicyServiceClient
}

func (s carryPerformerIDPolicy) Forward(ctx context.Context, rec carryPerformerIDRecord) error {
	_, err := s.client.ListPolicies(ctx, &insurancev1.ListPoliciesRequest{Filter: &insurancev1.ListPoliciesRequest_Filter{OwnerId: rec.PerformerID, Region: rec.Status}})
	return err
}

// carryPerformerIDConversationCalculation passes records to acme.messaging.v1.ConversationCalculationService.
type carryPerformerIDConversationCalculation struct {
	client messagingv1.ConversationCalculationServiceClient
}

func (s carryPerformerIDConversationCalculation) Forward(ctx context.Context, rec carryPerformerIDRecord) error {
	_, err := s.client.CalculateConversation(ctx, &messagingv1.CalculateConversationRequest{Conversation: &messagingv1.Conversation{ConversationId: rec.PerformerID}})
	return err
}

// carryPerformerIDShiftQuery writes records to acme.scheduling.v1.ShiftQueryService.
type carryPerformerIDShiftQuery struct {
	client schedulingv1.ShiftQueryServiceClient
}

func (s carryPerformerIDShiftQuery) Forward(ctx context.Context, rec carryPerformerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CountShifts, &schedulingv1.CountShiftsRequest{Filter: &schedulingv1.CountShiftsRequest_Filter{Query: rec.Status}})
	return err
}

// carryPerformerIDLogOnly only logs, for kinds no service takes yet.
type carryPerformerIDLogOnly struct{}

func (carryPerformerIDLogOnly) Forward(ctx context.Context, rec carryPerformerIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "performerid", rec.PerformerID)
	return nil
}

// dispatchCarryPerformerID picks the writer of a kind and runs it.
func dispatchCarryPerformerID(ctx context.Context, kind string, rec carryPerformerIDRecord, conn grpc.ClientConnInterface) error {
	write := carryPerformerIDLogOnly{}.Forward
	switch kind {
	case "policy":
		write = carryPerformerIDPolicy{client: insurancev1.NewPolicyServiceClient(conn)}.Forward
	case "conversation-calculation":
		write = carryPerformerIDConversationCalculation{client: messagingv1.NewConversationCalculationServiceClient(conn)}.Forward
	case "shift-query":
		write = carryPerformerIDShiftQuery{client: schedulingv1.NewShiftQueryServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
