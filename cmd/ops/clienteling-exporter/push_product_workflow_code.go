package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushProductWorkflowCode reads acme.catalog.v1.ProductWorkflowService/AdvanceProductWorkflow and hands what it keeps to the sink of its kind.
func pushProductWorkflowCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := catalogv1.NewProductWorkflowServiceClient(conn)
	resp, err := origin.AdvanceProductWorkflow(ctx, &catalogv1.AdvanceProductWorkflowRequest{Reason: "default-push-product-workflow-code"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductWorkflowService/AdvanceProductWorkflow: %w", err)
	}
	record := pushProductWorkflowCodeRecord{
		Code:          resp.GetProduct().GetCode(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
	}
	sinks := []pushProductWorkflowCodeWriter{
		pushProductWorkflowCodeLoyaltyMember{client: loyaltyv1.NewLoyaltyMemberServiceClient(conn)},
		pushProductWorkflowCodePreferenceImport{client: customersv1.NewPreferenceImportServiceClient(conn)},
		pushProductWorkflowCodeCheckoutSessionWorkflow{client: checkoutv1.NewCheckoutSessionWorkflowServiceClient(conn)},
	}
	return sinks[1].Send(ctx, record)
}

// pushProductWorkflowCodeWriter is where pushProductWorkflowCode hands each record.
type pushProductWorkflowCodeWriter interface {
	Send(ctx context.Context, rec pushProductWorkflowCodeRecord) error
}

// pushProductWorkflowCodeRecord is what pushProductWorkflowCode keeps of each AdvanceProductWorkflow response.
type pushProductWorkflowCodeRecord struct {
	Code          string
	CorrelationID string
}

// pushProductWorkflowCodeLoyaltyMember passes records to acme.loyalty.v1.LoyaltyMemberService.
type pushProductWorkflowCodeLoyaltyMember struct {
	client loyaltyv1.LoyaltyMemberServiceClient
}

func (s pushProductWorkflowCodeLoyaltyMember) Send(ctx context.Context, rec pushProductWorkflowCodeRecord) error {
	_, err := s.client.UpdateLoyaltyMember(ctx, &loyaltyv1.UpdateLoyaltyMemberRequest{LoyaltyMember: &loyaltyv1.LoyaltyMember{LoyaltyMemberId: rec.Code, CurrencyCode: rec.CorrelationID}})
	return err
}

// pushProductWorkflowCodePreferenceImport passes records to acme.customers.v1.PreferenceImportService.
type pushProductWorkflowCodePreferenceImport struct {
	client customersv1.PreferenceImportServiceClient
}

func (s pushProductWorkflowCodePreferenceImport) Send(ctx context.Context, rec pushProductWorkflowCodeRecord) error {
	_, err := s.client.GetPreferenceImportStatus(ctx, &customersv1.GetPreferenceImportStatusRequest{PreferenceId: rec.Code})
	return err
}

// pushProductWorkflowCodeCheckoutSessionWorkflow writes records to acme.checkout.v1.CheckoutSessionWorkflowService.
type pushProductWorkflowCodeCheckoutSessionWorkflow struct {
	client checkoutv1.CheckoutSessionWorkflowServiceClient
}

func (s pushProductWorkflowCodeCheckoutSessionWorkflow) Send(ctx context.Context, rec pushProductWorkflowCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalCheckoutSessionWorkflow, &checkoutv1.SignalCheckoutSessionWorkflowRequest{CheckoutSession: &checkoutv1.CheckoutSession{Notes: rec.Code}, Details: &checkoutv1.SignalCheckoutSessionWorkflowRequest_Details{Step: rec.CorrelationID}})
	return err
}
