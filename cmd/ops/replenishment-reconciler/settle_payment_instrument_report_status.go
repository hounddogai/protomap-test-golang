package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settlePaymentInstrumentReportStatus reads acme.payments.v1.PaymentInstrumentReportingService/FetchPaymentInstrumentReport and hands what it keeps to the sink of its kind.
func settlePaymentInstrumentReportStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := paymentsv1.NewPaymentInstrumentReportingServiceClient(conn)
	got, err := source.FetchPaymentInstrumentReport(ctx, &paymentsv1.FetchPaymentInstrumentReportRequest{PaymentInstrumentId: "nightly-settle-payment-instrument-report-status"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentInstrumentReportingService/FetchPaymentInstrumentReport: %w", err)
	}
	record := settlePaymentInstrumentReportStatusRecord{
		Status:              text.Normalize(got.GetResult().GetStatus()),
		CurrencyCode:        got.GetPaymentInstrument().GetCurrencyCode(),
		PaymentInstrumentID: got.GetPaymentInstrument().GetPaymentInstrumentId(),
		Message:             text.Normalize(got.GetResult().GetMessage()),
	}
	return actOnSettlePaymentInstrumentReportStatus(ctx, "workspace", record, conn)
}

// settlePaymentInstrumentReportStatusSink is where settlePaymentInstrumentReportStatus hands each record.
type settlePaymentInstrumentReportStatusSink interface {
	Deliver(ctx context.Context, rec settlePaymentInstrumentReportStatusRecord) error
}

// settlePaymentInstrumentReportStatusRecord is what settlePaymentInstrumentReportStatus keeps of each FetchPaymentInstrumentReport response.
type settlePaymentInstrumentReportStatusRecord struct {
	Status              string
	CurrencyCode        string
	PaymentInstrumentID string
	Message             string
}

// settlePaymentInstrumentReportStatusWorkspace writes records to acme.datahub.v1.WorkspaceService.
type settlePaymentInstrumentReportStatusWorkspace struct {
	client datahubv1.WorkspaceServiceClient
}

func (s settlePaymentInstrumentReportStatusWorkspace) Deliver(ctx context.Context, rec settlePaymentInstrumentReportStatusRecord) error {
	_, err := s.client.ListWorkspaces(ctx, &datahubv1.ListWorkspacesRequest{Page: &commonv1.PageRequest{PageToken: rec.PaymentInstrumentID}, Filter: &datahubv1.ListWorkspacesRequest_Filter{Region: rec.CurrencyCode}, OrderBy: rec.Status})
	return err
}

// settlePaymentInstrumentReportStatusReviewModerationValidation hands records to acme.reviews.v1.ReviewModerationValidationService.
type settlePaymentInstrumentReportStatusReviewModerationValidation struct {
	client reviewsv1.ReviewModerationValidationServiceClient
}

func (s settlePaymentInstrumentReportStatusReviewModerationValidation) Deliver(ctx context.Context, rec settlePaymentInstrumentReportStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainReviewModerationDecision, &reviewsv1.ExplainReviewModerationDecisionRequest{ReviewModeration: &reviewsv1.ReviewModeration{Subject: rec.Message, ReviewModerationId: rec.CurrencyCode}, ReviewModerationId: rec.PaymentInstrumentID})
	return err
}

// actOnSettlePaymentInstrumentReportStatus runs the action registered for kind.
func actOnSettlePaymentInstrumentReportStatus(ctx context.Context, kind string, rec settlePaymentInstrumentReportStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"workspace": func(ctx context.Context) error {
			return settlePaymentInstrumentReportStatusWorkspace{client: datahubv1.NewWorkspaceServiceClient(conn)}.Deliver(ctx, rec)
		},
		"review-moderation-validation": func(ctx context.Context) error {
			return settlePaymentInstrumentReportStatusReviewModerationValidation{client: reviewsv1.NewReviewModerationValidationServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
