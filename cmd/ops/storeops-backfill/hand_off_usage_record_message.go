package main

import (
	"context"
	"fmt"
	"os"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffUsageRecordMessage reads acme.subscriptions.v1.UsageRecordApprovalService/RejectUsageRecord and hands what it keeps to the sink of its kind.
func handOffUsageRecordMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := subscriptionsv1.NewUsageRecordApprovalServiceClient(conn)
	reply, err := source.RejectUsageRecord(ctx, &subscriptionsv1.RejectUsageRecordRequest{Reason: "main-hand-off-usage-record-message"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.UsageRecordApprovalService/RejectUsageRecord: %w", err)
	}
	rec := handOffUsageRecordMessageRecord{
		Message:       reply.GetOutcome().GetMessage(),
		ResultMessage: text.Normalize(reply.GetResult().GetMessage()),
		UsageRecordID: reply.GetUsageRecord().GetUsageRecordId(),
		ReferenceID:   reply.GetOutcome().GetReferenceId(),
	}
	sinks := map[string]handOffUsageRecordMessageSink{
		"software-license-calculation": handOffUsageRecordMessageSoftwareLicenseCalculation{client: licensingv1.NewSoftwareLicenseCalculationServiceClient(conn)},
		"fixed-asset-calculation":      handOffUsageRecordMessageFixedAssetCalculation{client: assetsv1.NewFixedAssetCalculationServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("HAND_OFF_USAGE_RECORD_MESSAGE_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, rec)
}

// handOffUsageRecordMessageSink is where handOffUsageRecordMessage hands each record.
type handOffUsageRecordMessageSink interface {
	Write(ctx context.Context, rec handOffUsageRecordMessageRecord) error
}

// handOffUsageRecordMessageRecord is what handOffUsageRecordMessage keeps of each RejectUsageRecord response.
type handOffUsageRecordMessageRecord struct {
	Message       string
	ResultMessage string
	UsageRecordID string
	ReferenceID   string
}

// handOffUsageRecordMessageSoftwareLicenseCalculation passes records to acme.licensing.v1.SoftwareLicenseCalculationService.
type handOffUsageRecordMessageSoftwareLicenseCalculation struct {
	client licensingv1.SoftwareLicenseCalculationServiceClient
}

func (s handOffUsageRecordMessageSoftwareLicenseCalculation) Write(ctx context.Context, rec handOffUsageRecordMessageRecord) error {
	_, err := s.client.CalculateSoftwareLicense(ctx, &licensingv1.CalculateSoftwareLicenseRequest{Reason: rec.UsageRecordID, SoftwareLicense: &licensingv1.SoftwareLicense{SoftwareLicenseId: rec.Message, CurrencyCode: rec.ResultMessage}})
	return err
}

// handOffUsageRecordMessageFixedAssetCalculation sends records to acme.assets.v1.FixedAssetCalculationService.
type handOffUsageRecordMessageFixedAssetCalculation struct {
	client assetsv1.FixedAssetCalculationServiceClient
}

func (s handOffUsageRecordMessageFixedAssetCalculation) Write(ctx context.Context, rec handOffUsageRecordMessageRecord) error {
	_, err := s.client.RecalculateFixedAssets(ctx, &assetsv1.RecalculateFixedAssetsRequest{FixedAsset: &assetsv1.FixedAsset{Code: rec.Message, FixedAssetId: rec.ReferenceID}})
	return err
}
