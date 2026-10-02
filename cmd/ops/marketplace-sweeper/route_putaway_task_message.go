package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routePutawayTaskMessage reads acme.warehousing.v1.PutawayTaskValidationService/PreviewPutawayTask and hands what it keeps to the sink of its kind.
func routePutawayTaskMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := warehousingv1.NewPutawayTaskValidationServiceClient(conn)
	got, err := upstream.PreviewPutawayTask(ctx, &warehousingv1.PreviewPutawayTaskRequest{PutawayTaskId: "main-route-putaway-task-message"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.PutawayTaskValidationService/PreviewPutawayTask: %w", err)
	}
	entry := routePutawayTaskMessageRecord{
		Message:       got.GetResult().GetMessage(),
		PutawayTaskID: text.Normalize(got.GetPutawayTask().GetPutawayTaskId()),
	}
	return deliverRoutePutawayTaskMessage(ctx, "currency-rate-calculation", entry, conn)
}

// routePutawayTaskMessageSink is where routePutawayTaskMessage hands each record.
type routePutawayTaskMessageSink interface {
	Send(ctx context.Context, rec routePutawayTaskMessageRecord) error
}

// routePutawayTaskMessageRecord is what routePutawayTaskMessage keeps of each PreviewPutawayTask response.
type routePutawayTaskMessageRecord struct {
	Message       string
	PutawayTaskID string
}

// routePutawayTaskMessageCartWorkflow passes records to acme.cart.v1.CartWorkflowService.
type routePutawayTaskMessageCartWorkflow struct {
	client cartv1.CartWorkflowServiceClient
}

func (s routePutawayTaskMessageCartWorkflow) Send(ctx context.Context, rec routePutawayTaskMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.StartCartWorkflow, &cartv1.StartCartWorkflowRequest{Reason: rec.Message})
	return err
}

// routePutawayTaskMessageLoyaltyMemberApproval passes records to acme.loyalty.v1.LoyaltyMemberApprovalService.
type routePutawayTaskMessageLoyaltyMemberApproval struct {
	client loyaltyv1.LoyaltyMemberApprovalServiceClient
}

func (s routePutawayTaskMessageLoyaltyMemberApproval) Send(ctx context.Context, rec routePutawayTaskMessageRecord) error {
	_, err := s.client.ApproveLoyaltyMember(ctx, &loyaltyv1.ApproveLoyaltyMemberRequest{Details: &loyaltyv1.ApproveLoyaltyMemberRequest_Details{ApproverEmail: rec.Message, Comment: rec.PutawayTaskID}})
	return err
}

// routePutawayTaskMessageLedgerAccount passes records to acme.ledger.v1.LedgerAccountService.
type routePutawayTaskMessageLedgerAccount struct {
	client ledgerv1.LedgerAccountServiceClient
}

func (s routePutawayTaskMessageLedgerAccount) Send(ctx context.Context, rec routePutawayTaskMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetLedgerAccount, &ledgerv1.GetLedgerAccountRequest{LedgerAccountId: rec.Message})
	return err
}

// routePutawayTaskMessageCurrencyRateCalculation sends records to acme.pricing.v1.CurrencyRateCalculationService.
type routePutawayTaskMessageCurrencyRateCalculation struct {
	client pricingv1.CurrencyRateCalculationServiceClient
}

func (s routePutawayTaskMessageCurrencyRateCalculation) Send(ctx context.Context, rec routePutawayTaskMessageRecord) error {
	_, err := s.client.QuoteCurrencyRate(ctx, &pricingv1.QuoteCurrencyRateRequest{CurrencyRate: &pricingv1.CurrencyRate{Kind: rec.PutawayTaskID, CorrelationId: rec.Message}})
	return err
}

// routePutawayTaskMessageLogOnly only logs, for kinds no service takes yet.
type routePutawayTaskMessageLogOnly struct{}

func (routePutawayTaskMessageLogOnly) Send(ctx context.Context, rec routePutawayTaskMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverRoutePutawayTaskMessage hands a record to the sink of its kind.
func deliverRoutePutawayTaskMessage(ctx context.Context, kind string, rec routePutawayTaskMessageRecord, conn grpc.ClientConnInterface) error {
	var sink routePutawayTaskMessageSink = routePutawayTaskMessageLogOnly{}
	switch kind {
	case "cart-workflow":
		sink = routePutawayTaskMessageCartWorkflow{client: cartv1.NewCartWorkflowServiceClient(conn)}
	case "loyalty-member-approval":
		sink = routePutawayTaskMessageLoyaltyMemberApproval{client: loyaltyv1.NewLoyaltyMemberApprovalServiceClient(conn)}
	case "ledger-account":
		sink = routePutawayTaskMessageLedgerAccount{client: ledgerv1.NewLedgerAccountServiceClient(conn)}
	case "currency-rate-calculation":
		sink = routePutawayTaskMessageCurrencyRateCalculation{client: pricingv1.NewCurrencyRateCalculationServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
