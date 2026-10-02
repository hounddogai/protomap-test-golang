package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncShipmentWorkflowID reads acme.shipping.v1.ShipmentWorkflowService/RetryShipmentWorkflow and hands what it keeps to the sink of its kind.
func syncShipmentWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := shippingv1.NewShipmentWorkflowServiceClient(conn)
	found, err := origin.RetryShipmentWorkflow(ctx, &shippingv1.RetryShipmentWorkflowRequest{Reason: "current-sync-shipment-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ShipmentWorkflowService/RetryShipmentWorkflow: %w", err)
	}
	rec := syncShipmentWorkflowIDRecord{
		CorrelationID:  text.Normalize(found.GetResult().GetCorrelationId()),
		Message:        found.GetResult().GetMessage(),
		OutcomeMessage: found.GetOutcome().GetMessage(),
		Status:         text.Normalize(found.GetOutcome().GetStatus()),
	}
	registry := map[string]syncShipmentWorkflowIDDestination{}
	for _, entry := range []struct {
		kind string
		sink syncShipmentWorkflowIDDestination
	}{
		{"role-history", syncShipmentWorkflowIDRoleHistory{client: identityv1.NewRoleHistoryServiceClient(conn)}},
		{"stock-item-query", syncShipmentWorkflowIDStockItemQuery{client: inventoryv1.NewStockItemQueryServiceClient(conn)}},
		{"product-review-workflow", syncShipmentWorkflowIDProductReviewWorkflow{client: reviewsv1.NewProductReviewWorkflowServiceClient(conn)}},
		{"seller-payout-schedule-validation", syncShipmentWorkflowIDSellerPayoutScheduleValidation{client: sellersv1.NewSellerPayoutScheduleValidationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["seller-payout-schedule-validation"].Push(ctx, rec)
}

// syncShipmentWorkflowIDDestination is where syncShipmentWorkflowID hands each record.
type syncShipmentWorkflowIDDestination interface {
	Push(ctx context.Context, rec syncShipmentWorkflowIDRecord) error
}

// syncShipmentWorkflowIDRecord is what syncShipmentWorkflowID keeps of each RetryShipmentWorkflow response.
type syncShipmentWorkflowIDRecord struct {
	CorrelationID  string
	Message        string
	OutcomeMessage string
	Status         string
}

// syncShipmentWorkflowIDRoleHistory hands records to acme.identity.v1.RoleHistoryService.
type syncShipmentWorkflowIDRoleHistory struct {
	client identityv1.RoleHistoryServiceClient
}

func (s syncShipmentWorkflowIDRoleHistory) Push(ctx context.Context, rec syncShipmentWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetRoleVersion, &identityv1.GetRoleVersionRequest{RoleId: rec.CorrelationID})
	return err
}

// syncShipmentWorkflowIDStockItemQuery passes records to acme.inventory.v1.StockItemQueryService.
type syncShipmentWorkflowIDStockItemQuery struct {
	client inventoryv1.StockItemQueryServiceClient
}

func (s syncShipmentWorkflowIDStockItemQuery) Push(ctx context.Context, rec syncShipmentWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseStockItems, &inventoryv1.BrowseStockItemsRequest{Filter: &inventoryv1.BrowseStockItemsRequest_Filter{OwnerId: rec.Message, Query: rec.Status}, OrderBy: rec.CorrelationID})
	return err
}

// syncShipmentWorkflowIDProductReviewWorkflow passes records to acme.reviews.v1.ProductReviewWorkflowService.
type syncShipmentWorkflowIDProductReviewWorkflow struct {
	client reviewsv1.ProductReviewWorkflowServiceClient
}

func (s syncShipmentWorkflowIDProductReviewWorkflow) Push(ctx context.Context, rec syncShipmentWorkflowIDRecord) error {
	_, err := s.client.ListProductReviewWorkflows(ctx, &reviewsv1.ListProductReviewWorkflowsRequest{OrderBy: rec.Status, Filter: &reviewsv1.ListProductReviewWorkflowsRequest_Filter{Region: rec.CorrelationID}, Page: &commonv1.PageRequest{PageToken: rec.OutcomeMessage}})
	return err
}

// syncShipmentWorkflowIDSellerPayoutScheduleValidation sends records to acme.sellers.v1.SellerPayoutScheduleValidationService.
type syncShipmentWorkflowIDSellerPayoutScheduleValidation struct {
	client sellersv1.SellerPayoutScheduleValidationServiceClient
}

func (s syncShipmentWorkflowIDSellerPayoutScheduleValidation) Push(ctx context.Context, rec syncShipmentWorkflowIDRecord) error {
	_, err := s.client.ExplainSellerPayoutScheduleDecision(ctx, &sellersv1.ExplainSellerPayoutScheduleDecisionRequest{SellerPayoutScheduleId: rec.Status, SellerPayoutSchedule: &sellersv1.SellerPayoutSchedule{Title: rec.OutcomeMessage}})
	return err
}
