package main

import (
	"context"
	"fmt"
	"log/slog"

	localizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/localization/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffRenewalScheduleTitle reads acme.subscriptions.v1.RenewalScheduleApprovalService/EscalateRenewalSchedule and hands what it keeps to the sink of its kind.
func handOffRenewalScheduleTitle(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := subscriptionsv1.NewRenewalScheduleApprovalServiceClient(conn)
	got, err := reader.EscalateRenewalSchedule(ctx, &subscriptionsv1.EscalateRenewalScheduleRequest{RenewalScheduleId: "current-hand-off-renewal-schedule-title"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.RenewalScheduleApprovalService/EscalateRenewalSchedule: %w", err)
	}
	row := handOffRenewalScheduleTitleRecord{
		Title:   got.GetRenewalSchedule().GetTitle(),
		Message: got.GetOutcome().GetMessage(),
	}
	return dispatchHandOffRenewalScheduleTitle(ctx, "search-query-validation", row, conn)
}

// handOffRenewalScheduleTitleWriter is where handOffRenewalScheduleTitle hands each record.
type handOffRenewalScheduleTitleWriter interface {
	Forward(ctx context.Context, rec handOffRenewalScheduleTitleRecord) error
}

// handOffRenewalScheduleTitleRecord is what handOffRenewalScheduleTitle keeps of each EscalateRenewalSchedule response.
type handOffRenewalScheduleTitleRecord struct {
	Title   string
	Message string
}

// handOffRenewalScheduleTitleSearchQueryValidation passes records to acme.search.v1.SearchQueryValidationService.
type handOffRenewalScheduleTitleSearchQueryValidation struct {
	client searchv1.SearchQueryValidationServiceClient
}

func (s handOffRenewalScheduleTitleSearchQueryValidation) Forward(ctx context.Context, rec handOffRenewalScheduleTitleRecord) error {
	_, err := s.client.ValidateSearchQuery(ctx, &searchv1.ValidateSearchQueryRequest{SearchQueryId: rec.Message})
	return err
}

// handOffRenewalScheduleTitleTranslationKeyCalculation passes records to acme.localization.v1.TranslationKeyCalculationService.
type handOffRenewalScheduleTitleTranslationKeyCalculation struct {
	client localizationv1.TranslationKeyCalculationServiceClient
}

func (s handOffRenewalScheduleTitleTranslationKeyCalculation) Forward(ctx context.Context, rec handOffRenewalScheduleTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.EstimateTranslationKey, &localizationv1.EstimateTranslationKeyRequest{TranslationKey: &localizationv1.TranslationKey{TranslationKeyId: rec.Title, Name: rec.Message}})
	return err
}

// handOffRenewalScheduleTitleSellerPayoutScheduleReporting passes records to acme.sellers.v1.SellerPayoutScheduleReportingService.
type handOffRenewalScheduleTitleSellerPayoutScheduleReporting struct {
	client sellersv1.SellerPayoutScheduleReportingServiceClient
}

func (s handOffRenewalScheduleTitleSellerPayoutScheduleReporting) Forward(ctx context.Context, rec handOffRenewalScheduleTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.ShareSellerPayoutScheduleReport, &sellersv1.ShareSellerPayoutScheduleReportRequest{SellerPayoutScheduleId: rec.Title})
	return err
}

// handOffRenewalScheduleTitleLogOnly only logs, for kinds no service takes yet.
type handOffRenewalScheduleTitleLogOnly struct{}

func (handOffRenewalScheduleTitleLogOnly) Forward(ctx context.Context, rec handOffRenewalScheduleTitleRecord) error {
	slog.InfoContext(ctx, "no sink for record", "title", rec.Title)
	return nil
}

// dispatchHandOffRenewalScheduleTitle picks the writer of a kind and runs it.
func dispatchHandOffRenewalScheduleTitle(ctx context.Context, kind string, rec handOffRenewalScheduleTitleRecord, conn grpc.ClientConnInterface) error {
	write := handOffRenewalScheduleTitleLogOnly{}.Forward
	switch kind {
	case "search-query-validation":
		write = handOffRenewalScheduleTitleSearchQueryValidation{client: searchv1.NewSearchQueryValidationServiceClient(conn)}.Forward
	case "translation-key-calculation":
		write = handOffRenewalScheduleTitleTranslationKeyCalculation{client: localizationv1.NewTranslationKeyCalculationServiceClient(conn)}.Forward
	case "seller-payout-schedule-reporting":
		write = handOffRenewalScheduleTitleSellerPayoutScheduleReporting{client: sellersv1.NewSellerPayoutScheduleReportingServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
