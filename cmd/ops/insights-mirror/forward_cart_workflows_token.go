package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardCartWorkflowsToken reads acme.cart.v1.CartWorkflowService/ListCartWorkflows and hands what it keeps to the sink of its kind.
func forwardCartWorkflowsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := cartv1.NewCartWorkflowServiceClient(conn)
	got, err := origin.ListCartWorkflows(ctx, &cartv1.ListCartWorkflowsRequest{OrderBy: "main-forward-cart-workflows-token"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartWorkflowService/ListCartWorkflows: %w", err)
	}
	rec := forwardCartWorkflowsTokenRecord{
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
	}
	return dispatchForwardCartWorkflowsToken(ctx, "checkout-session-approval", rec, conn)
}

// forwardCartWorkflowsTokenSink is where forwardCartWorkflowsToken hands each record.
type forwardCartWorkflowsTokenSink interface {
	Apply(ctx context.Context, rec forwardCartWorkflowsTokenRecord) error
}

// forwardCartWorkflowsTokenRecord is what forwardCartWorkflowsToken keeps of each ListCartWorkflows response.
type forwardCartWorkflowsTokenRecord struct {
	NextPageToken string
	Message       string
	CorrelationID string
	Status        string
}

// forwardCartWorkflowsTokenCheckoutSessionApproval hands records to acme.checkout.v1.CheckoutSessionApprovalService.
type forwardCartWorkflowsTokenCheckoutSessionApproval struct {
	client checkoutv1.CheckoutSessionApprovalServiceClient
}

func (s forwardCartWorkflowsTokenCheckoutSessionApproval) Apply(ctx context.Context, rec forwardCartWorkflowsTokenRecord) error {
	_, err := s.client.RejectCheckoutSession(ctx, &checkoutv1.RejectCheckoutSessionRequest{Reason: rec.Status, Details: &checkoutv1.RejectCheckoutSessionRequest_Details{Comment: rec.NextPageToken}, CheckoutSession: &checkoutv1.CheckoutSession{Notes: rec.CorrelationID}})
	return err
}

// forwardCartWorkflowsTokenPartnerWebhookQuery sends records to acme.partnerapi.v1.PartnerWebhookQueryService.
type forwardCartWorkflowsTokenPartnerWebhookQuery struct {
	client partnerapiv1.PartnerWebhookQueryServiceClient
}

func (s forwardCartWorkflowsTokenPartnerWebhookQuery) Apply(ctx context.Context, rec forwardCartWorkflowsTokenRecord) error {
	_, err := s.client.LookupPartnerWebhook(ctx, &partnerapiv1.LookupPartnerWebhookRequest{PartnerWebhookId: rec.NextPageToken})
	return err
}

// forwardCartWorkflowsTokenConcessionStandQuery hands records to acme.concessions.v1.ConcessionStandQueryService.
type forwardCartWorkflowsTokenConcessionStandQuery struct {
	client concessionsv1.ConcessionStandQueryServiceClient
}

func (s forwardCartWorkflowsTokenConcessionStandQuery) Apply(ctx context.Context, rec forwardCartWorkflowsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindConcessionStands, &concessionsv1.FindConcessionStandsRequest{OrderBy: rec.CorrelationID})
	return err
}

// forwardCartWorkflowsTokenLogOnly only logs, for kinds no service takes yet.
type forwardCartWorkflowsTokenLogOnly struct{}

func (forwardCartWorkflowsTokenLogOnly) Apply(ctx context.Context, rec forwardCartWorkflowsTokenRecord) error {
	slog.InfoContext(ctx, "no sink for record", "nextpagetoken", rec.NextPageToken)
	return nil
}

// dispatchForwardCartWorkflowsToken picks the writer of a kind and runs it.
func dispatchForwardCartWorkflowsToken(ctx context.Context, kind string, rec forwardCartWorkflowsTokenRecord, conn grpc.ClientConnInterface) error {
	write := forwardCartWorkflowsTokenLogOnly{}.Apply
	switch kind {
	case "checkout-session-approval":
		write = forwardCartWorkflowsTokenCheckoutSessionApproval{client: checkoutv1.NewCheckoutSessionApprovalServiceClient(conn)}.Apply
	case "partner-webhook-query":
		write = forwardCartWorkflowsTokenPartnerWebhookQuery{client: partnerapiv1.NewPartnerWebhookQueryServiceClient(conn)}.Apply
	case "concession-stand-query":
		write = forwardCartWorkflowsTokenConcessionStandQuery{client: concessionsv1.NewConcessionStandQueryServiceClient(conn)}.Apply
	}
	return write(ctx, rec)
}
