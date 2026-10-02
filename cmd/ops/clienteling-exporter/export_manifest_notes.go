package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// exportManifestNotes reads acme.shipping.v1.ManifestCalculationService/SimulateManifest and hands what it keeps to the sink of its kind.
func exportManifestNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := shippingv1.NewManifestCalculationServiceClient(conn)
	got, err := origin.SimulateManifest(ctx, &shippingv1.SimulateManifestRequest{ManifestId: "default-export-manifest-notes"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ManifestCalculationService/SimulateManifest: %w", err)
	}
	entry := exportManifestNotesRecord{
		Notes:   got.GetManifest().GetNotes(),
		Message: text.Normalize(got.GetResult().GetMessage()),
	}
	return actOnExportManifestNotes(ctx, "subscription-query", entry, conn)
}

// exportManifestNotesTarget is where exportManifestNotes hands each record.
type exportManifestNotesTarget interface {
	Forward(ctx context.Context, rec exportManifestNotesRecord) error
}

// exportManifestNotesRecord is what exportManifestNotes keeps of each SimulateManifest response.
type exportManifestNotesRecord struct {
	Notes   string
	Message string
}

// exportManifestNotesRefundReporting writes records to acme.payments.v1.RefundReportingService.
type exportManifestNotesRefundReporting struct {
	client paymentsv1.RefundReportingServiceClient
}

func (s exportManifestNotesRefundReporting) Forward(ctx context.Context, rec exportManifestNotesRecord) error {
	_, err := s.client.ScheduleRefundReport(ctx, &paymentsv1.ScheduleRefundReportRequest{Details: &paymentsv1.ScheduleRefundReportRequest_Details{Format: rec.Notes, Cron: rec.Message}})
	return err
}

// exportManifestNotesPartnerWebhookApproval passes records to acme.partnerapi.v1.PartnerWebhookApprovalService.
type exportManifestNotesPartnerWebhookApproval struct {
	client partnerapiv1.PartnerWebhookApprovalServiceClient
}

func (s exportManifestNotesPartnerWebhookApproval) Forward(ctx context.Context, rec exportManifestNotesRecord) error {
	_, err := s.client.SubmitPartnerWebhook(ctx, &partnerapiv1.SubmitPartnerWebhookRequest{PartnerWebhookId: rec.Notes, PartnerWebhook: &partnerapiv1.PartnerWebhook{PartnerWebhookId: rec.Message}})
	return err
}

// exportManifestNotesCryptoKey hands records to acme.keymanagement.v1.CryptoKeyService.
type exportManifestNotesCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s exportManifestNotesCryptoKey) Forward(ctx context.Context, rec exportManifestNotesRecord) error {
	_, err := s.client.UpdateCryptoKey(ctx, &keymanagementv1.UpdateCryptoKeyRequest{CryptoKey: &keymanagementv1.CryptoKey{CryptoKeyId: rec.Notes, CurrencyCode: rec.Message}})
	return err
}

// exportManifestNotesSubscriptionQuery passes records to acme.subscriptions.v1.SubscriptionQueryService.
type exportManifestNotesSubscriptionQuery struct {
	client subscriptionsv1.SubscriptionQueryServiceClient
}

func (s exportManifestNotesSubscriptionQuery) Forward(ctx context.Context, rec exportManifestNotesRecord) error {
	_, err := s.client.FindSubscriptions(ctx, &subscriptionsv1.FindSubscriptionsRequest{Page: &commonv1.PageRequest{PageToken: rec.Notes}, Filter: &subscriptionsv1.FindSubscriptionsRequest_Filter{Region: rec.Message}})
	return err
}

// actOnExportManifestNotes runs the action registered for kind.
func actOnExportManifestNotes(ctx context.Context, kind string, rec exportManifestNotesRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"refund-reporting": func(ctx context.Context) error {
			return exportManifestNotesRefundReporting{client: paymentsv1.NewRefundReportingServiceClient(conn)}.Forward(ctx, rec)
		},
		"partner-webhook-approval": func(ctx context.Context) error {
			return exportManifestNotesPartnerWebhookApproval{client: partnerapiv1.NewPartnerWebhookApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"crypto-key": func(ctx context.Context) error {
			return exportManifestNotesCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)}.Forward(ctx, rec)
		},
		"subscription-query": func(ctx context.Context) error {
			return exportManifestNotesSubscriptionQuery{client: subscriptionsv1.NewSubscriptionQueryServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
