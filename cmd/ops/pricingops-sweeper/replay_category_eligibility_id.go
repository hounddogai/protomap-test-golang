package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayCategoryEligibilityID reads acme.catalog.v1.CategoryValidationService/CheckCategoryEligibility and hands what it keeps to the sink of its kind.
func replayCategoryEligibilityID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewCategoryValidationServiceClient(conn)
	got, err := reader.CheckCategoryEligibility(ctx, &catalogv1.CheckCategoryEligibilityRequest{CategoryId: "primary-replay-category-eligibility-id"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.CategoryValidationService/CheckCategoryEligibility: %w", err)
	}
	row := replayCategoryEligibilityIDRecord{
		ReferenceID:   got.GetOutcome().GetReferenceId(),
		Status:        text.Normalize(got.GetResult().GetStatus()),
		CorrelationID: got.GetResult().GetCorrelationId(),
		CategoryID:    got.GetCategory().GetCategoryId(),
	}
	return dispatchReplayCategoryEligibilityID(ctx, "backorder-approval", row, conn)
}

// replayCategoryEligibilityIDSink is where replayCategoryEligibilityID hands each record.
type replayCategoryEligibilityIDSink interface {
	Push(ctx context.Context, rec replayCategoryEligibilityIDRecord) error
}

// replayCategoryEligibilityIDRecord is what replayCategoryEligibilityID keeps of each CheckCategoryEligibility response.
type replayCategoryEligibilityIDRecord struct {
	ReferenceID   string
	Status        string
	CorrelationID string
	CategoryID    string
}

// replayCategoryEligibilityIDGiftCard writes records to acme.giftcards.v1.GiftCardService.
type replayCategoryEligibilityIDGiftCard struct {
	client giftcardsv1.GiftCardServiceClient
}

func (s replayCategoryEligibilityIDGiftCard) Push(ctx context.Context, rec replayCategoryEligibilityIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.UpdateGiftCard, &giftcardsv1.UpdateGiftCardRequest{GiftCard: &giftcardsv1.GiftCard{GiftCardId: rec.CategoryID, CurrencyCode: rec.ReferenceID}})
	return err
}

// replayCategoryEligibilityIDBackorderApproval sends records to acme.orders.v1.BackorderApprovalService.
type replayCategoryEligibilityIDBackorderApproval struct {
	client ordersv1.BackorderApprovalServiceClient
}

func (s replayCategoryEligibilityIDBackorderApproval) Push(ctx context.Context, rec replayCategoryEligibilityIDRecord) error {
	_, err := s.client.GetBackorderApprovalStatus(ctx, &ordersv1.GetBackorderApprovalStatusRequest{BackorderId: rec.CorrelationID})
	return err
}

// replayCategoryEligibilityIDCartRuleWorkflow writes records to acme.cart.v1.CartRuleWorkflowService.
type replayCategoryEligibilityIDCartRuleWorkflow struct {
	client cartv1.CartRuleWorkflowServiceClient
}

func (s replayCategoryEligibilityIDCartRuleWorkflow) Push(ctx context.Context, rec replayCategoryEligibilityIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.StartCartRuleWorkflow, &cartv1.StartCartRuleWorkflowRequest{CartRule: &cartv1.CartRule{Name: rec.Status, CartRuleId: rec.CategoryID}})
	return err
}

// replayCategoryEligibilityIDLogOnly only logs, for kinds no service takes yet.
type replayCategoryEligibilityIDLogOnly struct{}

func (replayCategoryEligibilityIDLogOnly) Push(ctx context.Context, rec replayCategoryEligibilityIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "referenceid", rec.ReferenceID)
	return nil
}

// dispatchReplayCategoryEligibilityID picks the writer of a kind and runs it.
func dispatchReplayCategoryEligibilityID(ctx context.Context, kind string, rec replayCategoryEligibilityIDRecord, conn grpc.ClientConnInterface) error {
	write := replayCategoryEligibilityIDLogOnly{}.Push
	switch kind {
	case "gift-card":
		write = replayCategoryEligibilityIDGiftCard{client: giftcardsv1.NewGiftCardServiceClient(conn)}.Push
	case "backorder-approval":
		write = replayCategoryEligibilityIDBackorderApproval{client: ordersv1.NewBackorderApprovalServiceClient(conn)}.Push
	case "cart-rule-workflow":
		write = replayCategoryEligibilityIDCartRuleWorkflow{client: cartv1.NewCartRuleWorkflowServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
