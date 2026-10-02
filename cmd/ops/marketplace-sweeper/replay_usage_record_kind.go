package main

import (
	"context"
	"fmt"
	"log/slog"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayUsageRecordKind reads acme.subscriptions.v1.UsageRecordValidationService/PreviewUsageRecord and hands what it keeps to the sink of its kind.
func replayUsageRecordKind(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := subscriptionsv1.NewUsageRecordValidationServiceClient(conn)
	found, err := reader.PreviewUsageRecord(ctx, &subscriptionsv1.PreviewUsageRecordRequest{UsageRecordId: "live-replay-usage-record-kind"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.UsageRecordValidationService/PreviewUsageRecord: %w", err)
	}
	record := replayUsageRecordKindRecord{
		Kind:          found.GetUsageRecord().GetKind(),
		CorrelationID: found.GetUsageRecord().GetCorrelationId(),
		ReferenceID:   found.GetOutcome().GetReferenceId(),
	}
	return deliverReplayUsageRecordKind(ctx, "payment-workflow", record, conn)
}

// replayUsageRecordKindWriter is where replayUsageRecordKind hands each record.
type replayUsageRecordKindWriter interface {
	Send(ctx context.Context, rec replayUsageRecordKindRecord) error
}

// replayUsageRecordKindRecord is what replayUsageRecordKind keeps of each PreviewUsageRecord response.
type replayUsageRecordKindRecord struct {
	Kind          string
	CorrelationID string
	ReferenceID   string
}

// replayUsageRecordKindPaymentWorkflow hands records to acme.payments.v1.PaymentWorkflowService.
type replayUsageRecordKindPaymentWorkflow struct {
	client paymentsv1.PaymentWorkflowServiceClient
}

func (s replayUsageRecordKindPaymentWorkflow) Send(ctx context.Context, rec replayUsageRecordKindRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryPaymentWorkflow, &paymentsv1.RetryPaymentWorkflowRequest{Payment: &paymentsv1.Payment{Number: rec.Kind, PaymentId: rec.CorrelationID}, Details: &paymentsv1.RetryPaymentWorkflowRequest_Details{Step: rec.ReferenceID}})
	return err
}

// replayUsageRecordKindAuditEventValidation passes records to acme.audit.v1.AuditEventValidationService.
type replayUsageRecordKindAuditEventValidation struct {
	client auditv1.AuditEventValidationServiceClient
}

func (s replayUsageRecordKindAuditEventValidation) Send(ctx context.Context, rec replayUsageRecordKindRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewAuditEvent, &auditv1.PreviewAuditEventRequest{Reason: rec.ReferenceID, AuditEvent: &auditv1.AuditEvent{Kind: rec.CorrelationID}})
	return err
}

// replayUsageRecordKindLogOnly only logs, for kinds no service takes yet.
type replayUsageRecordKindLogOnly struct{}

func (replayUsageRecordKindLogOnly) Send(ctx context.Context, rec replayUsageRecordKindRecord) error {
	slog.InfoContext(ctx, "no sink for record", "kind", rec.Kind)
	return nil
}

// deliverReplayUsageRecordKind hands a record to the sink of its kind.
func deliverReplayUsageRecordKind(ctx context.Context, kind string, rec replayUsageRecordKindRecord, conn grpc.ClientConnInterface) error {
	var sink replayUsageRecordKindWriter = replayUsageRecordKindLogOnly{}
	switch kind {
	case "payment-workflow":
		sink = replayUsageRecordKindPaymentWorkflow{client: paymentsv1.NewPaymentWorkflowServiceClient(conn)}
	case "audit-event-validation":
		sink = replayUsageRecordKindAuditEventValidation{client: auditv1.NewAuditEventValidationServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
