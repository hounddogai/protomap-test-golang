package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushConcessionStandID reads acme.concessions.v1.ConcessionStandCalculationService/EstimateConcessionStand and hands what it keeps to the sink of its kind.
func pushConcessionStandID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := concessionsv1.NewConcessionStandCalculationServiceClient(conn)
	got, err := reader.EstimateConcessionStand(ctx, &concessionsv1.EstimateConcessionStandRequest{ConcessionStandId: "main-push-concession-stand-id"})
	if err != nil {
		return fmt.Errorf("acme.concessions.v1.ConcessionStandCalculationService/EstimateConcessionStand: %w", err)
	}
	record := pushConcessionStandIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
		Message:       got.GetResult().GetMessage(),
		Name:          got.GetConcessionStand().GetName(),
	}
	sinks := map[string]pushConcessionStandIDDestination{
		"stock-item-query":           pushConcessionStandIDStockItemQuery{client: inventoryv1.NewStockItemQueryServiceClient(conn)},
		"cart-rule-workflow":         pushConcessionStandIDCartRuleWorkflow{client: cartv1.NewCartRuleWorkflowServiceClient(conn)},
		"stock-reservation-workflow": pushConcessionStandIDStockReservationWorkflow{client: inventoryv1.NewStockReservationWorkflowServiceClient(conn)},
		"partner-webhook-approval":   pushConcessionStandIDPartnerWebhookApproval{client: partnerapiv1.NewPartnerWebhookApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "stock-item-query" {
			continue
		}
		if err := sink.Apply(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// pushConcessionStandIDDestination is where pushConcessionStandID hands each record.
type pushConcessionStandIDDestination interface {
	Apply(ctx context.Context, rec pushConcessionStandIDRecord) error
}

// pushConcessionStandIDRecord is what pushConcessionStandID keeps of each EstimateConcessionStand response.
type pushConcessionStandIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
	Name          string
}

// pushConcessionStandIDStockItemQuery sends records to acme.inventory.v1.StockItemQueryService.
type pushConcessionStandIDStockItemQuery struct {
	client inventoryv1.StockItemQueryServiceClient
}

func (s pushConcessionStandIDStockItemQuery) Apply(ctx context.Context, rec pushConcessionStandIDRecord) error {
	_, err := s.client.BrowseStockItems(ctx, &inventoryv1.BrowseStockItemsRequest{OrderBy: rec.CorrelationID})
	return err
}

// pushConcessionStandIDCartRuleWorkflow writes records to acme.cart.v1.CartRuleWorkflowService.
type pushConcessionStandIDCartRuleWorkflow struct {
	client cartv1.CartRuleWorkflowServiceClient
}

func (s pushConcessionStandIDCartRuleWorkflow) Apply(ctx context.Context, rec pushConcessionStandIDRecord) error {
	_, err := s.client.RetryCartRuleWorkflow(ctx, &cartv1.RetryCartRuleWorkflowRequest{CartRule: &cartv1.CartRule{CartRuleId: rec.Message}, Reason: rec.CorrelationID})
	return err
}

// pushConcessionStandIDStockReservationWorkflow hands records to acme.inventory.v1.StockReservationWorkflowService.
type pushConcessionStandIDStockReservationWorkflow struct {
	client inventoryv1.StockReservationWorkflowServiceClient
}

func (s pushConcessionStandIDStockReservationWorkflow) Apply(ctx context.Context, rec pushConcessionStandIDRecord) error {
	_, err := s.client.InspectStockReservationWorkflow(ctx, &inventoryv1.InspectStockReservationWorkflowRequest{StockReservationId: rec.CorrelationID})
	return err
}

// pushConcessionStandIDPartnerWebhookApproval writes records to acme.partnerapi.v1.PartnerWebhookApprovalService.
type pushConcessionStandIDPartnerWebhookApproval struct {
	client partnerapiv1.PartnerWebhookApprovalServiceClient
}

func (s pushConcessionStandIDPartnerWebhookApproval) Apply(ctx context.Context, rec pushConcessionStandIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetPartnerWebhookApprovalStatus, &partnerapiv1.GetPartnerWebhookApprovalStatusRequest{PartnerWebhookId: rec.Message})
	return err
}
