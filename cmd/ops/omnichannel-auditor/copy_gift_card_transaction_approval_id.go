package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyGiftCardTransactionApprovalID reads acme.giftcards.v1.GiftCardTransactionApprovalService/CommentGiftCardTransactionApproval and hands what it keeps to the sink of its kind.
func copyGiftCardTransactionApprovalID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := giftcardsv1.NewGiftCardTransactionApprovalServiceClient(conn)
	reply, err := upstream.CommentGiftCardTransactionApproval(ctx, &giftcardsv1.CommentGiftCardTransactionApprovalRequest{GiftCardTransactionId: "nightly-copy-gift-card-transaction-approval-id"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardTransactionApprovalService/CommentGiftCardTransactionApproval: %w", err)
	}
	rec := copyGiftCardTransactionApprovalIDRecord{
		CorrelationID: reply.GetGiftCardTransaction().GetCorrelationId(),
		Source:        reply.GetGiftCardTransaction().GetSource(),
	}
	registry := map[string]copyGiftCardTransactionApprovalIDDestination{}
	for _, entry := range []struct {
		kind string
		sink copyGiftCardTransactionApprovalIDDestination
	}{
		{"partner-webhook-notification", copyGiftCardTransactionApprovalIDPartnerWebhookNotification{client: partnerapiv1.NewPartnerWebhookNotificationServiceClient(conn)}},
		{"policy-calculation", copyGiftCardTransactionApprovalIDPolicyCalculation{client: insurancev1.NewPolicyCalculationServiceClient(conn)}},
		{"points-ledger-approval", copyGiftCardTransactionApprovalIDPointsLedgerApproval{client: loyaltyv1.NewPointsLedgerApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["points-ledger-approval"].Forward(ctx, rec)
}

// copyGiftCardTransactionApprovalIDDestination is where copyGiftCardTransactionApprovalID hands each record.
type copyGiftCardTransactionApprovalIDDestination interface {
	Forward(ctx context.Context, rec copyGiftCardTransactionApprovalIDRecord) error
}

// copyGiftCardTransactionApprovalIDRecord is what copyGiftCardTransactionApprovalID keeps of each CommentGiftCardTransactionApproval response.
type copyGiftCardTransactionApprovalIDRecord struct {
	CorrelationID string
	Source        string
}

// copyGiftCardTransactionApprovalIDPartnerWebhookNotification writes records to acme.partnerapi.v1.PartnerWebhookNotificationService.
type copyGiftCardTransactionApprovalIDPartnerWebhookNotification struct {
	client partnerapiv1.PartnerWebhookNotificationServiceClient
}

func (s copyGiftCardTransactionApprovalIDPartnerWebhookNotification) Forward(ctx context.Context, rec copyGiftCardTransactionApprovalIDRecord) error {
	_, err := s.client.SubscribePartnerWebhookUpdates(ctx, &partnerapiv1.SubscribePartnerWebhookUpdatesRequest{Details: &partnerapiv1.SubscribePartnerWebhookUpdatesRequest_Details{Channel: rec.CorrelationID}})
	return err
}

// copyGiftCardTransactionApprovalIDPolicyCalculation writes records to acme.insurance.v1.PolicyCalculationService.
type copyGiftCardTransactionApprovalIDPolicyCalculation struct {
	client insurancev1.PolicyCalculationServiceClient
}

func (s copyGiftCardTransactionApprovalIDPolicyCalculation) Forward(ctx context.Context, rec copyGiftCardTransactionApprovalIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.QuotePolicy, &insurancev1.QuotePolicyRequest{Policy: &insurancev1.Policy{PolicyId: rec.Source}})
	return err
}

// copyGiftCardTransactionApprovalIDPointsLedgerApproval passes records to acme.loyalty.v1.PointsLedgerApprovalService.
type copyGiftCardTransactionApprovalIDPointsLedgerApproval struct {
	client loyaltyv1.PointsLedgerApprovalServiceClient
}

func (s copyGiftCardTransactionApprovalIDPointsLedgerApproval) Forward(ctx context.Context, rec copyGiftCardTransactionApprovalIDRecord) error {
	_, err := s.client.RejectPointsLedger(ctx, &loyaltyv1.RejectPointsLedgerRequest{Reason: rec.Source})
	return err
}
