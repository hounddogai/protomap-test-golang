package main

import (
	"context"
	"fmt"
	"log/slog"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	patientappv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patientapp/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffOrderNoteDecisionMessage reads acme.orders.v1.OrderNoteValidationService/ExplainOrderNoteDecision and hands what it keeps to the sink of its kind.
func handOffOrderNoteDecisionMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := ordersv1.NewOrderNoteValidationServiceClient(conn)
	found, err := origin.ExplainOrderNoteDecision(ctx, &ordersv1.ExplainOrderNoteDecisionRequest{Reason: "live-hand-off-order-note-decision-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderNoteValidationService/ExplainOrderNoteDecision: %w", err)
	}
	record := handOffOrderNoteDecisionMessageRecord{
		Message:     text.Normalize(found.GetResult().GetMessage()),
		Source:      text.Normalize(found.GetOrderNote().GetSource()),
		ReferenceID: text.Normalize(found.GetOutcome().GetReferenceId()),
	}
	return deliverHandOffOrderNoteDecisionMessage(ctx, "order-amendment-approval", record, conn)
}

// handOffOrderNoteDecisionMessageWriter is where handOffOrderNoteDecisionMessage hands each record.
type handOffOrderNoteDecisionMessageWriter interface {
	Deliver(ctx context.Context, rec handOffOrderNoteDecisionMessageRecord) error
}

// handOffOrderNoteDecisionMessageRecord is what handOffOrderNoteDecisionMessage keeps of each ExplainOrderNoteDecision response.
type handOffOrderNoteDecisionMessageRecord struct {
	Message     string
	Source      string
	ReferenceID string
}

// handOffOrderNoteDecisionMessageRedemptionImport hands records to acme.promotions.v1.RedemptionImportService.
type handOffOrderNoteDecisionMessageRedemptionImport struct {
	client promotionsv1.RedemptionImportServiceClient
}

func (s handOffOrderNoteDecisionMessageRedemptionImport) Deliver(ctx context.Context, rec handOffOrderNoteDecisionMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetRedemptionImportStatus, &promotionsv1.GetRedemptionImportStatusRequest{RedemptionId: rec.Message})
	return err
}

// handOffOrderNoteDecisionMessagePatientHome passes records to acme.patientapp.v1.PatientHomeService.
type handOffOrderNoteDecisionMessagePatientHome struct {
	client patientappv1.PatientHomeServiceClient
}

func (s handOffOrderNoteDecisionMessagePatientHome) Deliver(ctx context.Context, rec handOffOrderNoteDecisionMessageRecord) error {
	_, err := s.client.ListPatientHomes(ctx, &patientappv1.ListPatientHomesRequest{Filter: &patientappv1.ListPatientHomesRequest_Filter{Query: rec.Message}, OrderBy: rec.Source})
	return err
}

// handOffOrderNoteDecisionMessageOrderAmendmentApproval writes records to acme.orders.v1.OrderAmendmentApprovalService.
type handOffOrderNoteDecisionMessageOrderAmendmentApproval struct {
	client ordersv1.OrderAmendmentApprovalServiceClient
}

func (s handOffOrderNoteDecisionMessageOrderAmendmentApproval) Deliver(ctx context.Context, rec handOffOrderNoteDecisionMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentOrderAmendmentApproval, &ordersv1.CommentOrderAmendmentApprovalRequest{OrderAmendment: &ordersv1.OrderAmendment{Notes: rec.Source}})
	return err
}

// handOffOrderNoteDecisionMessagePaymentInstrumentReporting hands records to acme.payments.v1.PaymentInstrumentReportingService.
type handOffOrderNoteDecisionMessagePaymentInstrumentReporting struct {
	client paymentsv1.PaymentInstrumentReportingServiceClient
}

func (s handOffOrderNoteDecisionMessagePaymentInstrumentReporting) Deliver(ctx context.Context, rec handOffOrderNoteDecisionMessageRecord) error {
	_, err := s.client.SchedulePaymentInstrumentReport(ctx, &paymentsv1.SchedulePaymentInstrumentReportRequest{Details: &paymentsv1.SchedulePaymentInstrumentReportRequest_Details{Cron: rec.Message, Format: rec.Source}})
	return err
}

// handOffOrderNoteDecisionMessageLogOnly only logs, for kinds no service takes yet.
type handOffOrderNoteDecisionMessageLogOnly struct{}

func (handOffOrderNoteDecisionMessageLogOnly) Deliver(ctx context.Context, rec handOffOrderNoteDecisionMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverHandOffOrderNoteDecisionMessage hands a record to the sink of its kind.
func deliverHandOffOrderNoteDecisionMessage(ctx context.Context, kind string, rec handOffOrderNoteDecisionMessageRecord, conn grpc.ClientConnInterface) error {
	var sink handOffOrderNoteDecisionMessageWriter = handOffOrderNoteDecisionMessageLogOnly{}
	switch kind {
	case "redemption-import":
		sink = handOffOrderNoteDecisionMessageRedemptionImport{client: promotionsv1.NewRedemptionImportServiceClient(conn)}
	case "patient-home":
		sink = handOffOrderNoteDecisionMessagePatientHome{client: patientappv1.NewPatientHomeServiceClient(conn)}
	case "order-amendment-approval":
		sink = handOffOrderNoteDecisionMessageOrderAmendmentApproval{client: ordersv1.NewOrderAmendmentApprovalServiceClient(conn)}
	case "payment-instrument-reporting":
		sink = handOffOrderNoteDecisionMessagePaymentInstrumentReporting{client: paymentsv1.NewPaymentInstrumentReportingServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
