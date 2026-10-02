package main

import (
	"context"
	"fmt"
	"log/slog"

	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	fanportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fanportal/v1"
	messagingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/messaging/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffConversationCalculationMessage reads acme.messaging.v1.ConversationCalculationService/ExplainConversationCalculation and hands what it keeps to the sink of its kind.
func handOffConversationCalculationMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := messagingv1.NewConversationCalculationServiceClient(conn)
	reply, err := upstream.ExplainConversationCalculation(ctx, &messagingv1.ExplainConversationCalculationRequest{Reason: "default-hand-off-conversation-calculation-message"})
	if err != nil {
		return fmt.Errorf("acme.messaging.v1.ConversationCalculationService/ExplainConversationCalculation: %w", err)
	}
	entry := handOffConversationCalculationMessageRecord{
		Message: reply.GetOutcome().GetMessage(),
		Status:  text.Normalize(reply.GetResult().GetStatus()),
	}
	return dispatchHandOffConversationCalculationMessage(ctx, "compliance-case-query", entry, conn)
}

// handOffConversationCalculationMessageTarget is where handOffConversationCalculationMessage hands each record.
type handOffConversationCalculationMessageTarget interface {
	Send(ctx context.Context, rec handOffConversationCalculationMessageRecord) error
}

// handOffConversationCalculationMessageRecord is what handOffConversationCalculationMessage keeps of each ExplainConversationCalculation response.
type handOffConversationCalculationMessageRecord struct {
	Message string
	Status  string
}

// handOffConversationCalculationMessageComplianceCaseQuery sends records to acme.compliance.v1.ComplianceCaseQueryService.
type handOffConversationCalculationMessageComplianceCaseQuery struct {
	client compliancev1.ComplianceCaseQueryServiceClient
}

func (s handOffConversationCalculationMessageComplianceCaseQuery) Send(ctx context.Context, rec handOffConversationCalculationMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CountComplianceCases, &compliancev1.CountComplianceCasesRequest{OrderBy: rec.Status, Filter: &compliancev1.CountComplianceCasesRequest_Filter{OwnerId: rec.Message}})
	return err
}

// handOffConversationCalculationMessageFanSession sends records to acme.fanportal.v1.FanSessionService.
type handOffConversationCalculationMessageFanSession struct {
	client fanportalv1.FanSessionServiceClient
}

func (s handOffConversationCalculationMessageFanSession) Send(ctx context.Context, rec handOffConversationCalculationMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchFanSessions, &fanportalv1.SearchFanSessionsRequest{Filter: &fanportalv1.SearchFanSessionsRequest_Filter{OwnerId: rec.Status, Region: rec.Message}})
	return err
}

// handOffConversationCalculationMessageRestockDecisionApproval sends records to acme.returns.v1.RestockDecisionApprovalService.
type handOffConversationCalculationMessageRestockDecisionApproval struct {
	client returnsv1.RestockDecisionApprovalServiceClient
}

func (s handOffConversationCalculationMessageRestockDecisionApproval) Send(ctx context.Context, rec handOffConversationCalculationMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubmitRestockDecision, &returnsv1.SubmitRestockDecisionRequest{Details: &returnsv1.SubmitRestockDecisionRequest_Details{Comment: rec.Message}})
	return err
}

// handOffConversationCalculationMessageLogOnly only logs, for kinds no service takes yet.
type handOffConversationCalculationMessageLogOnly struct{}

func (handOffConversationCalculationMessageLogOnly) Send(ctx context.Context, rec handOffConversationCalculationMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchHandOffConversationCalculationMessage picks the writer of a kind and runs it.
func dispatchHandOffConversationCalculationMessage(ctx context.Context, kind string, rec handOffConversationCalculationMessageRecord, conn grpc.ClientConnInterface) error {
	write := handOffConversationCalculationMessageLogOnly{}.Send
	switch kind {
	case "compliance-case-query":
		write = handOffConversationCalculationMessageComplianceCaseQuery{client: compliancev1.NewComplianceCaseQueryServiceClient(conn)}.Send
	case "fan-session":
		write = handOffConversationCalculationMessageFanSession{client: fanportalv1.NewFanSessionServiceClient(conn)}.Send
	case "restock-decision-approval":
		write = handOffConversationCalculationMessageRestockDecisionApproval{client: returnsv1.NewRestockDecisionApprovalServiceClient(conn)}.Send
	}
	return write(ctx, rec)
}
