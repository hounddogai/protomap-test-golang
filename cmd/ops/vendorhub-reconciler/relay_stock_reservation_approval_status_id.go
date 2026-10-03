package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// relayStockReservationApprovalStatusID reads acme.inventory.v1.StockReservationApprovalService/GetStockReservationApprovalStatus and hands what it keeps to the sink of its kind.
func relayStockReservationApprovalStatusID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := inventoryv1.NewStockReservationApprovalServiceClient(conn)
	reply, err := upstream.GetStockReservationApprovalStatus(ctx, &inventoryv1.GetStockReservationApprovalStatusRequest{StockReservationId: "current-relay-stock-reservation-approval-status-id"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.StockReservationApprovalService/GetStockReservationApprovalStatus: %w", err)
	}
	row := relayStockReservationApprovalStatusIDRecord{
		StockReservationID: text.Normalize(reply.GetStockReservation().GetStockReservationId()),
		Status:             reply.GetResult().GetStatus(),
		Message:            reply.GetResult().GetMessage(),
		CorrelationID:      text.Normalize(reply.GetResult().GetCorrelationId()),
	}
	return dispatchRelayStockReservationApprovalStatusID(ctx, "product-variant-validation", row, conn)
}

// relayStockReservationApprovalStatusIDWriter is where relayStockReservationApprovalStatusID hands each record.
type relayStockReservationApprovalStatusIDWriter interface {
	Forward(ctx context.Context, rec relayStockReservationApprovalStatusIDRecord) error
}

// relayStockReservationApprovalStatusIDRecord is what relayStockReservationApprovalStatusID keeps of each GetStockReservationApprovalStatus response.
type relayStockReservationApprovalStatusIDRecord struct {
	StockReservationID string
	Status             string
	Message            string
	CorrelationID      string
}

// relayStockReservationApprovalStatusIDDisputeLifecycle writes records to acme.payments.v1.DisputeLifecycleService.
type relayStockReservationApprovalStatusIDDisputeLifecycle struct {
	client paymentsv1.DisputeLifecycleServiceClient
}

func (s relayStockReservationApprovalStatusIDDisputeLifecycle) Forward(ctx context.Context, rec relayStockReservationApprovalStatusIDRecord) error {
	_, err := s.client.ScheduleDisputeExpiry(ctx, &paymentsv1.ScheduleDisputeExpiryRequest{Details: &paymentsv1.ScheduleDisputeExpiryRequest_Details{InitiatedBy: rec.StockReservationID}, Dispute: &paymentsv1.Dispute{Subject: rec.Message, DisputeId: rec.Status}})
	return err
}

// relayStockReservationApprovalStatusIDCartRuleWorkflow passes records to acme.cart.v1.CartRuleWorkflowService.
type relayStockReservationApprovalStatusIDCartRuleWorkflow struct {
	client cartv1.CartRuleWorkflowServiceClient
}

func (s relayStockReservationApprovalStatusIDCartRuleWorkflow) Forward(ctx context.Context, rec relayStockReservationApprovalStatusIDRecord) error {
	_, err := s.client.AdvanceCartRuleWorkflow(ctx, &cartv1.AdvanceCartRuleWorkflowRequest{CartRuleId: rec.Status, Details: &cartv1.AdvanceCartRuleWorkflowRequest_Details{Step: rec.StockReservationID}})
	return err
}

// relayStockReservationApprovalStatusIDProductVariantValidation passes records to acme.catalog.v1.ProductVariantValidationService.
type relayStockReservationApprovalStatusIDProductVariantValidation struct {
	client catalogv1.ProductVariantValidationServiceClient
}

func (s relayStockReservationApprovalStatusIDProductVariantValidation) Forward(ctx context.Context, rec relayStockReservationApprovalStatusIDRecord) error {
	_, err := s.client.ValidateProductVariant(ctx, &catalogv1.ValidateProductVariantRequest{Details: &catalogv1.ValidateProductVariantRequest_Details{Locale: rec.CorrelationID}, ProductVariantId: rec.Message, ProductVariant: &catalogv1.ProductVariant{Name: rec.StockReservationID}})
	return err
}

// relayStockReservationApprovalStatusIDLogOnly only logs, for kinds no service takes yet.
type relayStockReservationApprovalStatusIDLogOnly struct{}

func (relayStockReservationApprovalStatusIDLogOnly) Forward(ctx context.Context, rec relayStockReservationApprovalStatusIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "stockreservationid", rec.StockReservationID)
	return nil
}

// dispatchRelayStockReservationApprovalStatusID picks the writer of a kind and runs it.
func dispatchRelayStockReservationApprovalStatusID(ctx context.Context, kind string, rec relayStockReservationApprovalStatusIDRecord, conn grpc.ClientConnInterface) error {
	write := relayStockReservationApprovalStatusIDLogOnly{}.Forward
	switch kind {
	case "dispute-lifecycle":
		write = relayStockReservationApprovalStatusIDDisputeLifecycle{client: paymentsv1.NewDisputeLifecycleServiceClient(conn)}.Forward
	case "cart-rule-workflow":
		write = relayStockReservationApprovalStatusIDCartRuleWorkflow{client: cartv1.NewCartRuleWorkflowServiceClient(conn)}.Forward
	case "product-variant-validation":
		write = relayStockReservationApprovalStatusIDProductVariantValidation{client: catalogv1.NewProductVariantValidationServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
