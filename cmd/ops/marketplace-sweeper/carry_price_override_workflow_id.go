package main

import (
	"context"
	"fmt"
	"os"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryPriceOverrideWorkflowID reads acme.pricing.v1.PriceOverrideWorkflowService/RetryPriceOverrideWorkflow and hands what it keeps to the sink of its kind.
func carryPriceOverrideWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := pricingv1.NewPriceOverrideWorkflowServiceClient(conn)
	resp, err := origin.RetryPriceOverrideWorkflow(ctx, &pricingv1.RetryPriceOverrideWorkflowRequest{Reason: "nightly-carry-price-override-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.PriceOverrideWorkflowService/RetryPriceOverrideWorkflow: %w", err)
	}
	row := carryPriceOverrideWorkflowIDRecord{
		ReferenceID:     text.Normalize(resp.GetOutcome().GetReferenceId()),
		PriceOverrideID: text.Normalize(resp.GetPriceOverride().GetPriceOverrideId()),
		Name:            resp.GetPriceOverride().GetName(),
		Message:         text.Normalize(resp.GetResult().GetMessage()),
	}
	sinks := map[string]carryPriceOverrideWorkflowIDWriter{
		"return-label-query":      carryPriceOverrideWorkflowIDReturnLabelQuery{client: returnsv1.NewReturnLabelQueryServiceClient(conn)},
		"payment-intent-approval": carryPriceOverrideWorkflowIDPaymentIntentApproval{client: checkoutv1.NewPaymentIntentApprovalServiceClient(conn)},
		"stock-movement-workflow": carryPriceOverrideWorkflowIDStockMovementWorkflow{client: inventoryv1.NewStockMovementWorkflowServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("CARRY_PRICE_OVERRIDE_WORKFLOW_ID_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, row)
}

// carryPriceOverrideWorkflowIDWriter is where carryPriceOverrideWorkflowID hands each record.
type carryPriceOverrideWorkflowIDWriter interface {
	Write(ctx context.Context, rec carryPriceOverrideWorkflowIDRecord) error
}

// carryPriceOverrideWorkflowIDRecord is what carryPriceOverrideWorkflowID keeps of each RetryPriceOverrideWorkflow response.
type carryPriceOverrideWorkflowIDRecord struct {
	ReferenceID     string
	PriceOverrideID string
	Name            string
	Message         string
}

// carryPriceOverrideWorkflowIDReturnLabelQuery sends records to acme.returns.v1.ReturnLabelQueryService.
type carryPriceOverrideWorkflowIDReturnLabelQuery struct {
	client returnsv1.ReturnLabelQueryServiceClient
}

func (s carryPriceOverrideWorkflowIDReturnLabelQuery) Write(ctx context.Context, rec carryPriceOverrideWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CountReturnLabels, &returnsv1.CountReturnLabelsRequest{Page: &commonv1.PageRequest{PageToken: rec.ReferenceID}, Filter: &returnsv1.CountReturnLabelsRequest_Filter{OwnerId: rec.Message}, OrderBy: rec.Name})
	return err
}

// carryPriceOverrideWorkflowIDPaymentIntentApproval sends records to acme.checkout.v1.PaymentIntentApprovalService.
type carryPriceOverrideWorkflowIDPaymentIntentApproval struct {
	client checkoutv1.PaymentIntentApprovalServiceClient
}

func (s carryPriceOverrideWorkflowIDPaymentIntentApproval) Write(ctx context.Context, rec carryPriceOverrideWorkflowIDRecord) error {
	_, err := s.client.ListPendingPaymentIntents(ctx, &checkoutv1.ListPendingPaymentIntentsRequest{OrderBy: rec.PriceOverrideID, Filter: &checkoutv1.ListPendingPaymentIntentsRequest_Filter{Query: rec.ReferenceID, Region: rec.Name}})
	return err
}

// carryPriceOverrideWorkflowIDStockMovementWorkflow passes records to acme.inventory.v1.StockMovementWorkflowService.
type carryPriceOverrideWorkflowIDStockMovementWorkflow struct {
	client inventoryv1.StockMovementWorkflowServiceClient
}

func (s carryPriceOverrideWorkflowIDStockMovementWorkflow) Write(ctx context.Context, rec carryPriceOverrideWorkflowIDRecord) error {
	_, err := s.client.ResumeStockMovementWorkflow(ctx, &inventoryv1.ResumeStockMovementWorkflowRequest{StockMovement: &inventoryv1.StockMovement{Kind: rec.Name}, StockMovementId: rec.PriceOverrideID})
	return err
}
