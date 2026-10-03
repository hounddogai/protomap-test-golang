package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"google.golang.org/grpc"
)

// mirrorGiftCardTransactionMessage reads acme.giftcards.v1.GiftCardTransactionLifecycleService/ReinstateGiftCardTransaction and hands what it keeps to the sink of its kind.
func mirrorGiftCardTransactionMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := giftcardsv1.NewGiftCardTransactionLifecycleServiceClient(conn)
	resp, err := source.ReinstateGiftCardTransaction(ctx, &giftcardsv1.ReinstateGiftCardTransactionRequest{Reason: "current-mirror-gift-card-transaction-message"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardTransactionLifecycleService/ReinstateGiftCardTransaction: %w", err)
	}
	entry := mirrorGiftCardTransactionMessageRecord{
		Message:               resp.GetResult().GetMessage(),
		CorrelationID:         resp.GetGiftCardTransaction().GetCorrelationId(),
		GiftCardTransactionID: resp.GetGiftCardTransaction().GetGiftCardTransactionId(),
	}
	return deliverMirrorGiftCardTransactionMessage(ctx, "category-workflow", entry, conn)
}

// mirrorGiftCardTransactionMessageDestination is where mirrorGiftCardTransactionMessage hands each record.
type mirrorGiftCardTransactionMessageDestination interface {
	Push(ctx context.Context, rec mirrorGiftCardTransactionMessageRecord) error
}

// mirrorGiftCardTransactionMessageRecord is what mirrorGiftCardTransactionMessage keeps of each ReinstateGiftCardTransaction response.
type mirrorGiftCardTransactionMessageRecord struct {
	Message               string
	CorrelationID         string
	GiftCardTransactionID string
}

// mirrorGiftCardTransactionMessageUsageRecordCalculation hands records to acme.subscriptions.v1.UsageRecordCalculationService.
type mirrorGiftCardTransactionMessageUsageRecordCalculation struct {
	client subscriptionsv1.UsageRecordCalculationServiceClient
}

func (s mirrorGiftCardTransactionMessageUsageRecordCalculation) Push(ctx context.Context, rec mirrorGiftCardTransactionMessageRecord) error {
	_, err := s.client.RecalculateUsageRecords(ctx, &subscriptionsv1.RecalculateUsageRecordsRequest{Details: &subscriptionsv1.RecalculateUsageRecordsRequest_Details{CurrencyCode: rec.CorrelationID}, UsageRecord: &subscriptionsv1.UsageRecord{CorrelationId: rec.GiftCardTransactionID, Kind: rec.Message}})
	return err
}

// mirrorGiftCardTransactionMessageCategoryWorkflow passes records to acme.catalog.v1.CategoryWorkflowService.
type mirrorGiftCardTransactionMessageCategoryWorkflow struct {
	client catalogv1.CategoryWorkflowServiceClient
}

func (s mirrorGiftCardTransactionMessageCategoryWorkflow) Push(ctx context.Context, rec mirrorGiftCardTransactionMessageRecord) error {
	_, err := s.client.SignalCategoryWorkflow(ctx, &catalogv1.SignalCategoryWorkflowRequest{Reason: rec.Message, Details: &catalogv1.SignalCategoryWorkflowRequest_Details{Step: rec.GiftCardTransactionID, InitiatedBy: rec.CorrelationID}})
	return err
}

// mirrorGiftCardTransactionMessageLogOnly only logs, for kinds no service takes yet.
type mirrorGiftCardTransactionMessageLogOnly struct{}

func (mirrorGiftCardTransactionMessageLogOnly) Push(ctx context.Context, rec mirrorGiftCardTransactionMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverMirrorGiftCardTransactionMessage hands a record to the sink of its kind.
func deliverMirrorGiftCardTransactionMessage(ctx context.Context, kind string, rec mirrorGiftCardTransactionMessageRecord, conn grpc.ClientConnInterface) error {
	var sink mirrorGiftCardTransactionMessageDestination = mirrorGiftCardTransactionMessageLogOnly{}
	switch kind {
	case "usage-record-calculation":
		sink = mirrorGiftCardTransactionMessageUsageRecordCalculation{client: subscriptionsv1.NewUsageRecordCalculationServiceClient(conn)}
	case "category-workflow":
		sink = mirrorGiftCardTransactionMessageCategoryWorkflow{client: catalogv1.NewCategoryWorkflowServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
