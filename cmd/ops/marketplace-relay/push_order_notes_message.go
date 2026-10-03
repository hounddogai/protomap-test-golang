package main

import (
	"context"
	"fmt"
	"log/slog"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushOrderNotesMessage reads acme.orders.v1.OrderNoteSyncService/ReconcileOrderNotes and hands what it keeps to the sink of its kind.
func pushOrderNotesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ordersv1.NewOrderNoteSyncServiceClient(conn)
	got, err := source.ReconcileOrderNotes(ctx, &ordersv1.ReconcileOrderNotesRequest{OrderNoteId: "nightly-push-order-notes-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderNoteSyncService/ReconcileOrderNotes: %w", err)
	}
	rec := pushOrderNotesMessageRecord{
		Message:       got.GetOutcome().GetMessage(),
		Status:        got.GetResult().GetStatus(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
	}
	return dispatchPushOrderNotesMessage(ctx, "search-query-validation", rec, conn)
}

// pushOrderNotesMessageDestination is where pushOrderNotesMessage hands each record.
type pushOrderNotesMessageDestination interface {
	Deliver(ctx context.Context, rec pushOrderNotesMessageRecord) error
}

// pushOrderNotesMessageRecord is what pushOrderNotesMessage keeps of each ReconcileOrderNotes response.
type pushOrderNotesMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
}

// pushOrderNotesMessageGiftCardValidation sends records to acme.giftcards.v1.GiftCardValidationService.
type pushOrderNotesMessageGiftCardValidation struct {
	client giftcardsv1.GiftCardValidationServiceClient
}

func (s pushOrderNotesMessageGiftCardValidation) Deliver(ctx context.Context, rec pushOrderNotesMessageRecord) error {
	_, err := s.client.ExplainGiftCardDecision(ctx, &giftcardsv1.ExplainGiftCardDecisionRequest{GiftCard: &giftcardsv1.GiftCard{CurrencyCode: rec.CorrelationID}, GiftCardId: rec.Status})
	return err
}

// pushOrderNotesMessageReplenishmentPlanValidation writes records to acme.inventory.v1.ReplenishmentPlanValidationService.
type pushOrderNotesMessageReplenishmentPlanValidation struct {
	client inventoryv1.ReplenishmentPlanValidationServiceClient
}

func (s pushOrderNotesMessageReplenishmentPlanValidation) Deliver(ctx context.Context, rec pushOrderNotesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckReplenishmentPlanEligibility, &inventoryv1.CheckReplenishmentPlanEligibilityRequest{ReplenishmentPlan: &inventoryv1.ReplenishmentPlan{Number: rec.Status, Notes: rec.CorrelationID, ReplenishmentPlanId: rec.Message}})
	return err
}

// pushOrderNotesMessageSearchQueryValidation passes records to acme.search.v1.SearchQueryValidationService.
type pushOrderNotesMessageSearchQueryValidation struct {
	client searchv1.SearchQueryValidationServiceClient
}

func (s pushOrderNotesMessageSearchQueryValidation) Deliver(ctx context.Context, rec pushOrderNotesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.LintSearchQueries, &searchv1.LintSearchQueriesRequest{Reason: rec.CorrelationID, SearchQuery: &searchv1.SearchQuery{CorrelationId: rec.Message, Source: rec.Status}})
	return err
}

// pushOrderNotesMessageLogOnly only logs, for kinds no service takes yet.
type pushOrderNotesMessageLogOnly struct{}

func (pushOrderNotesMessageLogOnly) Deliver(ctx context.Context, rec pushOrderNotesMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchPushOrderNotesMessage picks the writer of a kind and runs it.
func dispatchPushOrderNotesMessage(ctx context.Context, kind string, rec pushOrderNotesMessageRecord, conn grpc.ClientConnInterface) error {
	write := pushOrderNotesMessageLogOnly{}.Deliver
	switch kind {
	case "gift-card-validation":
		write = pushOrderNotesMessageGiftCardValidation{client: giftcardsv1.NewGiftCardValidationServiceClient(conn)}.Deliver
	case "replenishment-plan-validation":
		write = pushOrderNotesMessageReplenishmentPlanValidation{client: inventoryv1.NewReplenishmentPlanValidationServiceClient(conn)}.Deliver
	case "search-query-validation":
		write = pushOrderNotesMessageSearchQueryValidation{client: searchv1.NewSearchQueryValidationServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
