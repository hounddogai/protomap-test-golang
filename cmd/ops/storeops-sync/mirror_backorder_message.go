package main

import (
	"context"
	"fmt"

	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	expensesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/expenses/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// mirrorBackorderMessage reads acme.orders.v1.BackorderApprovalService/RejectBackorder and hands what it keeps to the sink of its kind.
func mirrorBackorderMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := ordersv1.NewBackorderApprovalServiceClient(conn)
	found, err := origin.RejectBackorder(ctx, &ordersv1.RejectBackorderRequest{Reason: "default-mirror-backorder-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.BackorderApprovalService/RejectBackorder: %w", err)
	}
	rec := mirrorBackorderMessageRecord{
		Message:       found.GetResult().GetMessage(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Status:        text.Normalize(found.GetOutcome().GetStatus()),
	}
	sinks := map[string]mirrorBackorderMessageSink{
		"inspection-validation":      mirrorBackorderMessageInspectionValidation{client: returnsv1.NewInspectionValidationServiceClient(conn)},
		"expense-report-calculation": mirrorBackorderMessageExpenseReportCalculation{client: expensesv1.NewExpenseReportCalculationServiceClient(conn)},
		"broadcast-query":            mirrorBackorderMessageBroadcastQuery{client: broadcastsv1.NewBroadcastQueryServiceClient(conn)},
		"feature-flag-validation":    mirrorBackorderMessageFeatureFlagValidation{client: featureflagsv1.NewFeatureFlagValidationServiceClient(conn)},
	}
	return routeMirrorBackorderMessage(ctx, "inspection-validation", rec, sinks)
}

// mirrorBackorderMessageSink is where mirrorBackorderMessage hands each record.
type mirrorBackorderMessageSink interface {
	Send(ctx context.Context, rec mirrorBackorderMessageRecord) error
}

// mirrorBackorderMessageRecord is what mirrorBackorderMessage keeps of each RejectBackorder response.
type mirrorBackorderMessageRecord struct {
	Message       string
	CorrelationID string
	Status        string
}

// mirrorBackorderMessageInspectionValidation writes records to acme.returns.v1.InspectionValidationService.
type mirrorBackorderMessageInspectionValidation struct {
	client returnsv1.InspectionValidationServiceClient
}

func (s mirrorBackorderMessageInspectionValidation) Send(ctx context.Context, rec mirrorBackorderMessageRecord) error {
	_, err := s.client.ExplainInspectionDecision(ctx, &returnsv1.ExplainInspectionDecisionRequest{InspectionId: rec.Message, Details: &returnsv1.ExplainInspectionDecisionRequest_Details{Locale: rec.Status}, Inspection: &returnsv1.Inspection{Subject: rec.CorrelationID}})
	return err
}

// mirrorBackorderMessageExpenseReportCalculation passes records to acme.expenses.v1.ExpenseReportCalculationService.
type mirrorBackorderMessageExpenseReportCalculation struct {
	client expensesv1.ExpenseReportCalculationServiceClient
}

func (s mirrorBackorderMessageExpenseReportCalculation) Send(ctx context.Context, rec mirrorBackorderMessageRecord) error {
	_, err := s.client.ExplainExpenseReportCalculation(ctx, &expensesv1.ExplainExpenseReportCalculationRequest{Reason: rec.Message, ExpenseReport: &expensesv1.ExpenseReport{Number: rec.CorrelationID}})
	return err
}

// mirrorBackorderMessageBroadcastQuery hands records to acme.broadcasts.v1.BroadcastQueryService.
type mirrorBackorderMessageBroadcastQuery struct {
	client broadcastsv1.BroadcastQueryServiceClient
}

func (s mirrorBackorderMessageBroadcastQuery) Send(ctx context.Context, rec mirrorBackorderMessageRecord) error {
	_, err := s.client.PeekBroadcast(ctx, &broadcastsv1.PeekBroadcastRequest{BroadcastId: rec.Message})
	return err
}

// mirrorBackorderMessageFeatureFlagValidation sends records to acme.featureflags.v1.FeatureFlagValidationService.
type mirrorBackorderMessageFeatureFlagValidation struct {
	client featureflagsv1.FeatureFlagValidationServiceClient
}

func (s mirrorBackorderMessageFeatureFlagValidation) Send(ctx context.Context, rec mirrorBackorderMessageRecord) error {
	_, err := s.client.LintFeatureFlags(ctx, &featureflagsv1.LintFeatureFlagsRequest{FeatureFlagId: rec.Status})
	return err
}

// routeMirrorBackorderMessage hands a record to the sink registered for kind.
func routeMirrorBackorderMessage(ctx context.Context, kind string, rec mirrorBackorderMessageRecord, sinks map[string]mirrorBackorderMessageSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
