package main

import (
	"context"
	"fmt"
	"log/slog"

	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyDisputeLifecycleSubject reads acme.payments.v1.DisputeLifecycleService/GetDisputeLifecycle and hands what it keeps to the sink of its kind.
func copyDisputeLifecycleSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := paymentsv1.NewDisputeLifecycleServiceClient(conn)
	reply, err := upstream.GetDisputeLifecycle(ctx, &paymentsv1.GetDisputeLifecycleRequest{DisputeId: "nightly-copy-dispute-lifecycle-subject"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.DisputeLifecycleService/GetDisputeLifecycle: %w", err)
	}
	rec := copyDisputeLifecycleSubjectRecord{
		Subject: text.Normalize(reply.GetDispute().GetSubject()),
		Message: reply.GetResult().GetMessage(),
	}
	return deliverCopyDisputeLifecycleSubject(ctx, "partner-integration-notification", rec, conn)
}

// copyDisputeLifecycleSubjectDestination is where copyDisputeLifecycleSubject hands each record.
type copyDisputeLifecycleSubjectDestination interface {
	Send(ctx context.Context, rec copyDisputeLifecycleSubjectRecord) error
}

// copyDisputeLifecycleSubjectRecord is what copyDisputeLifecycleSubject keeps of each GetDisputeLifecycle response.
type copyDisputeLifecycleSubjectRecord struct {
	Subject string
	Message string
}

// copyDisputeLifecycleSubjectRefundCalculation sends records to acme.payments.v1.RefundCalculationService.
type copyDisputeLifecycleSubjectRefundCalculation struct {
	client paymentsv1.RefundCalculationServiceClient
}

func (s copyDisputeLifecycleSubjectRefundCalculation) Send(ctx context.Context, rec copyDisputeLifecycleSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainRefundCalculation, &paymentsv1.ExplainRefundCalculationRequest{Details: &paymentsv1.ExplainRefundCalculationRequest_Details{Locale: rec.Subject}, RefundId: rec.Message})
	return err
}

// copyDisputeLifecycleSubjectPartnerIntegrationNotification sends records to acme.partnerapi.v1.PartnerIntegrationNotificationService.
type copyDisputeLifecycleSubjectPartnerIntegrationNotification struct {
	client partnerapiv1.PartnerIntegrationNotificationServiceClient
}

func (s copyDisputeLifecycleSubjectPartnerIntegrationNotification) Send(ctx context.Context, rec copyDisputeLifecycleSubjectRecord) error {
	_, err := s.client.GetPartnerIntegrationPreferences(ctx, &partnerapiv1.GetPartnerIntegrationPreferencesRequest{PartnerIntegrationId: rec.Subject})
	return err
}

// copyDisputeLifecycleSubjectLogOnly only logs, for kinds no service takes yet.
type copyDisputeLifecycleSubjectLogOnly struct{}

func (copyDisputeLifecycleSubjectLogOnly) Send(ctx context.Context, rec copyDisputeLifecycleSubjectRecord) error {
	slog.InfoContext(ctx, "no sink for record", "subject", rec.Subject)
	return nil
}

// deliverCopyDisputeLifecycleSubject hands a record to the sink of its kind.
func deliverCopyDisputeLifecycleSubject(ctx context.Context, kind string, rec copyDisputeLifecycleSubjectRecord, conn grpc.ClientConnInterface) error {
	var sink copyDisputeLifecycleSubjectDestination = copyDisputeLifecycleSubjectLogOnly{}
	switch kind {
	case "refund-calculation":
		sink = copyDisputeLifecycleSubjectRefundCalculation{client: paymentsv1.NewRefundCalculationServiceClient(conn)}
	case "partner-integration-notification":
		sink = copyDisputeLifecycleSubjectPartnerIntegrationNotification{client: partnerapiv1.NewPartnerIntegrationNotificationServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
