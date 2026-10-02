package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleGiftCardTransactionsID reads acme.giftcards.v1.GiftCardTransactionValidationService/LintGiftCardTransactions and hands what it keeps to the sink of its kind.
func settleGiftCardTransactionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := giftcardsv1.NewGiftCardTransactionValidationServiceClient(conn)
	reply, err := upstream.LintGiftCardTransactions(ctx, &giftcardsv1.LintGiftCardTransactionsRequest{GiftCardTransactionId: "nightly-settle-gift-card-transactions-id"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardTransactionValidationService/LintGiftCardTransactions: %w", err)
	}
	rec := settleGiftCardTransactionsIDRecord{
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Status:      reply.GetResult().GetStatus(),
		Message:     reply.GetOutcome().GetMessage(),
		Source:      reply.GetGiftCardTransaction().GetSource(),
	}
	sinks := map[string]settleGiftCardTransactionsIDWriter{
		"promotion-approval":       settleGiftCardTransactionsIDPromotionApproval{client: promotionsv1.NewPromotionApprovalServiceClient(conn)},
		"product-variant-approval": settleGiftCardTransactionsIDProductVariantApproval{client: catalogv1.NewProductVariantApprovalServiceClient(conn)},
		"seller-scorecard-sync":    settleGiftCardTransactionsIDSellerScorecardSync{client: sellersv1.NewSellerScorecardSyncServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "seller-scorecard-sync" {
			continue
		}
		if err := sink.Send(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// settleGiftCardTransactionsIDWriter is where settleGiftCardTransactionsID hands each record.
type settleGiftCardTransactionsIDWriter interface {
	Send(ctx context.Context, rec settleGiftCardTransactionsIDRecord) error
}

// settleGiftCardTransactionsIDRecord is what settleGiftCardTransactionsID keeps of each LintGiftCardTransactions response.
type settleGiftCardTransactionsIDRecord struct {
	ReferenceID string
	Status      string
	Message     string
	Source      string
}

// settleGiftCardTransactionsIDPromotionApproval sends records to acme.promotions.v1.PromotionApprovalService.
type settleGiftCardTransactionsIDPromotionApproval struct {
	client promotionsv1.PromotionApprovalServiceClient
}

func (s settleGiftCardTransactionsIDPromotionApproval) Send(ctx context.Context, rec settleGiftCardTransactionsIDRecord) error {
	_, err := s.client.RecallPromotion(ctx, &promotionsv1.RecallPromotionRequest{Promotion: &promotionsv1.Promotion{Description: rec.Message}, Details: &promotionsv1.RecallPromotionRequest_Details{ApproverEmail: rec.Status}})
	return err
}

// settleGiftCardTransactionsIDProductVariantApproval passes records to acme.catalog.v1.ProductVariantApprovalService.
type settleGiftCardTransactionsIDProductVariantApproval struct {
	client catalogv1.ProductVariantApprovalServiceClient
}

func (s settleGiftCardTransactionsIDProductVariantApproval) Send(ctx context.Context, rec settleGiftCardTransactionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentProductVariantApproval, &catalogv1.CommentProductVariantApprovalRequest{Reason: rec.Source})
	return err
}

// settleGiftCardTransactionsIDSellerScorecardSync passes records to acme.sellers.v1.SellerScorecardSyncService.
type settleGiftCardTransactionsIDSellerScorecardSync struct {
	client sellersv1.SellerScorecardSyncServiceClient
}

func (s settleGiftCardTransactionsIDSellerScorecardSync) Send(ctx context.Context, rec settleGiftCardTransactionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetSellerScorecardSyncState, &sellersv1.GetSellerScorecardSyncStateRequest{SellerScorecardId: rec.Status})
	return err
}
