package main

import (
	"context"
	"fmt"
	"log/slog"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffCouponMessage reads acme.promotions.v1.CouponApprovalService/EscalateCoupon and hands what it keeps to the sink of its kind.
func handOffCouponMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewCouponApprovalServiceClient(conn)
	found, err := origin.EscalateCoupon(ctx, &promotionsv1.EscalateCouponRequest{CouponId: "main-hand-off-coupon-message"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CouponApprovalService/EscalateCoupon: %w", err)
	}
	rec := handOffCouponMessageRecord{
		Message:      found.GetOutcome().GetMessage(),
		CouponID:     found.GetCoupon().GetCouponId(),
		ReferenceID:  found.GetOutcome().GetReferenceId(),
		CurrencyCode: text.Normalize(found.GetCoupon().GetCurrencyCode()),
	}
	return deliverHandOffCouponMessage(ctx, "seller-workflow", rec, conn)
}

// handOffCouponMessageWriter is where handOffCouponMessage hands each record.
type handOffCouponMessageWriter interface {
	Send(ctx context.Context, rec handOffCouponMessageRecord) error
}

// handOffCouponMessageRecord is what handOffCouponMessage keeps of each EscalateCoupon response.
type handOffCouponMessageRecord struct {
	Message      string
	CouponID     string
	ReferenceID  string
	CurrencyCode string
}

// handOffCouponMessageGiftCardQuery sends records to acme.giftcards.v1.GiftCardQueryService.
type handOffCouponMessageGiftCardQuery struct {
	client giftcardsv1.GiftCardQueryServiceClient
}

func (s handOffCouponMessageGiftCardQuery) Send(ctx context.Context, rec handOffCouponMessageRecord) error {
	_, err := s.client.PeekGiftCard(ctx, &giftcardsv1.PeekGiftCardRequest{GiftCardId: rec.CurrencyCode})
	return err
}

// handOffCouponMessageSellerWorkflow writes records to acme.sellers.v1.SellerWorkflowService.
type handOffCouponMessageSellerWorkflow struct {
	client sellersv1.SellerWorkflowServiceClient
}

func (s handOffCouponMessageSellerWorkflow) Send(ctx context.Context, rec handOffCouponMessageRecord) error {
	_, err := s.client.PauseSellerWorkflow(ctx, &sellersv1.PauseSellerWorkflowRequest{Details: &sellersv1.PauseSellerWorkflowRequest_Details{InitiatedBy: rec.Message}, SellerId: rec.CouponID, Reason: rec.ReferenceID})
	return err
}

// handOffCouponMessageLogOnly only logs, for kinds no service takes yet.
type handOffCouponMessageLogOnly struct{}

func (handOffCouponMessageLogOnly) Send(ctx context.Context, rec handOffCouponMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverHandOffCouponMessage hands a record to the sink of its kind.
func deliverHandOffCouponMessage(ctx context.Context, kind string, rec handOffCouponMessageRecord, conn grpc.ClientConnInterface) error {
	var sink handOffCouponMessageWriter = handOffCouponMessageLogOnly{}
	switch kind {
	case "gift-card-query":
		sink = handOffCouponMessageGiftCardQuery{client: giftcardsv1.NewGiftCardQueryServiceClient(conn)}
	case "seller-workflow":
		sink = handOffCouponMessageSellerWorkflow{client: sellersv1.NewSellerWorkflowServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
