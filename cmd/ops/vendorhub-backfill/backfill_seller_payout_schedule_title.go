package main

import (
	"context"
	"fmt"
	"log/slog"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillSellerPayoutScheduleTitle reads acme.sellers.v1.SellerPayoutScheduleApprovalService/ApproveSellerPayoutSchedule and hands what it keeps to the sink of its kind.
func backfillSellerPayoutScheduleTitle(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := sellersv1.NewSellerPayoutScheduleApprovalServiceClient(conn)
	found, err := reader.ApproveSellerPayoutSchedule(ctx, &sellersv1.ApproveSellerPayoutScheduleRequest{SellerPayoutScheduleId: "main-backfill-seller-payout-schedule-title"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerPayoutScheduleApprovalService/ApproveSellerPayoutSchedule: %w", err)
	}
	entry := backfillSellerPayoutScheduleTitleRecord{
		Title:       found.GetSellerPayoutSchedule().GetTitle(),
		Message:     found.GetResult().GetMessage(),
		Status:      found.GetResult().GetStatus(),
		ReferenceID: found.GetOutcome().GetReferenceId(),
	}
	return deliverBackfillSellerPayoutScheduleTitle(ctx, "synonym-history", entry, conn)
}

// backfillSellerPayoutScheduleTitleSink is where backfillSellerPayoutScheduleTitle hands each record.
type backfillSellerPayoutScheduleTitleSink interface {
	Write(ctx context.Context, rec backfillSellerPayoutScheduleTitleRecord) error
}

// backfillSellerPayoutScheduleTitleRecord is what backfillSellerPayoutScheduleTitle keeps of each ApproveSellerPayoutSchedule response.
type backfillSellerPayoutScheduleTitleRecord struct {
	Title       string
	Message     string
	Status      string
	ReferenceID string
}

// backfillSellerPayoutScheduleTitlePartnerWebhookValidation passes records to acme.partnerapi.v1.PartnerWebhookValidationService.
type backfillSellerPayoutScheduleTitlePartnerWebhookValidation struct {
	client partnerapiv1.PartnerWebhookValidationServiceClient
}

func (s backfillSellerPayoutScheduleTitlePartnerWebhookValidation) Write(ctx context.Context, rec backfillSellerPayoutScheduleTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.NormalizePartnerWebhook, &partnerapiv1.NormalizePartnerWebhookRequest{PartnerWebhook: &partnerapiv1.PartnerWebhook{Source: rec.Title, PartnerWebhookId: rec.ReferenceID}, PartnerWebhookId: rec.Message})
	return err
}

// backfillSellerPayoutScheduleTitleSynonymHistory passes records to acme.search.v1.SynonymHistoryService.
type backfillSellerPayoutScheduleTitleSynonymHistory struct {
	client searchv1.SynonymHistoryServiceClient
}

func (s backfillSellerPayoutScheduleTitleSynonymHistory) Write(ctx context.Context, rec backfillSellerPayoutScheduleTitleRecord) error {
	_, err := s.client.CompareSynonymVersions(ctx, &searchv1.CompareSynonymVersionsRequest{Reason: rec.ReferenceID, Synonym: &searchv1.Synonym{Description: rec.Title, Name: rec.Message}})
	return err
}

// backfillSellerPayoutScheduleTitleCheckoutSessionQuery passes records to acme.checkout.v1.CheckoutSessionQueryService.
type backfillSellerPayoutScheduleTitleCheckoutSessionQuery struct {
	client checkoutv1.CheckoutSessionQueryServiceClient
}

func (s backfillSellerPayoutScheduleTitleCheckoutSessionQuery) Write(ctx context.Context, rec backfillSellerPayoutScheduleTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupCheckoutSession, &checkoutv1.LookupCheckoutSessionRequest{CheckoutSessionId: rec.Title})
	return err
}

// backfillSellerPayoutScheduleTitleLogOnly only logs, for kinds no service takes yet.
type backfillSellerPayoutScheduleTitleLogOnly struct{}

func (backfillSellerPayoutScheduleTitleLogOnly) Write(ctx context.Context, rec backfillSellerPayoutScheduleTitleRecord) error {
	slog.InfoContext(ctx, "no sink for record", "title", rec.Title)
	return nil
}

// deliverBackfillSellerPayoutScheduleTitle hands a record to the sink of its kind.
func deliverBackfillSellerPayoutScheduleTitle(ctx context.Context, kind string, rec backfillSellerPayoutScheduleTitleRecord, conn grpc.ClientConnInterface) error {
	var sink backfillSellerPayoutScheduleTitleSink = backfillSellerPayoutScheduleTitleLogOnly{}
	switch kind {
	case "partner-webhook-validation":
		sink = backfillSellerPayoutScheduleTitlePartnerWebhookValidation{client: partnerapiv1.NewPartnerWebhookValidationServiceClient(conn)}
	case "synonym-history":
		sink = backfillSellerPayoutScheduleTitleSynonymHistory{client: searchv1.NewSynonymHistoryServiceClient(conn)}
	case "checkout-session-query":
		sink = backfillSellerPayoutScheduleTitleCheckoutSessionQuery{client: checkoutv1.NewCheckoutSessionQueryServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
