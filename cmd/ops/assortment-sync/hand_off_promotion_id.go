package main

import (
	"context"
	"fmt"
	"log/slog"

	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffPromotionID reads acme.promotions.v1.PromotionLifecycleService/TerminatePromotion and hands what it keeps to the sink of its kind.
func handOffPromotionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewPromotionLifecycleServiceClient(conn)
	got, err := origin.TerminatePromotion(ctx, &promotionsv1.TerminatePromotionRequest{PromotionId: "nightly-hand-off-promotion-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionLifecycleService/TerminatePromotion: %w", err)
	}
	record := handOffPromotionIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		ReferenceID:   got.GetOutcome().GetReferenceId(),
		PromotionID:   got.GetPromotion().GetPromotionId(),
		Status:        text.Normalize(got.GetOutcome().GetStatus()),
	}
	return dispatchHandOffPromotionID(ctx, "fuel-card-query", record, conn)
}

// handOffPromotionIDWriter is where handOffPromotionID hands each record.
type handOffPromotionIDWriter interface {
	Deliver(ctx context.Context, rec handOffPromotionIDRecord) error
}

// handOffPromotionIDRecord is what handOffPromotionID keeps of each TerminatePromotion response.
type handOffPromotionIDRecord struct {
	CorrelationID string
	ReferenceID   string
	PromotionID   string
	Status        string
}

// handOffPromotionIDTenantNotification hands records to acme.identity.v1.TenantNotificationService.
type handOffPromotionIDTenantNotification struct {
	client identityv1.TenantNotificationServiceClient
}

func (s handOffPromotionIDTenantNotification) Deliver(ctx context.Context, rec handOffPromotionIDRecord) error {
	_, err := s.client.SubscribeTenantUpdates(ctx, &identityv1.SubscribeTenantUpdatesRequest{Details: &identityv1.SubscribeTenantUpdatesRequest_Details{Channel: rec.PromotionID}})
	return err
}

// handOffPromotionIDShopperViewWorkflow passes records to acme.storefront.v1.ShopperViewWorkflowService.
type handOffPromotionIDShopperViewWorkflow struct {
	client storefrontv1.ShopperViewWorkflowServiceClient
}

func (s handOffPromotionIDShopperViewWorkflow) Deliver(ctx context.Context, rec handOffPromotionIDRecord) error {
	_, err := s.client.PauseShopperViewWorkflow(ctx, &storefrontv1.PauseShopperViewWorkflowRequest{ShopperViewId: rec.ReferenceID, ShopperView: &storefrontv1.ShopperView{Name: rec.CorrelationID}, Details: &storefrontv1.PauseShopperViewWorkflowRequest_Details{Step: rec.Status}})
	return err
}

// handOffPromotionIDFuelCardQuery passes records to acme.fuel.v1.FuelCardQueryService.
type handOffPromotionIDFuelCardQuery struct {
	client fuelv1.FuelCardQueryServiceClient
}

func (s handOffPromotionIDFuelCardQuery) Deliver(ctx context.Context, rec handOffPromotionIDRecord) error {
	_, err := s.client.FindFuelCards(ctx, &fuelv1.FindFuelCardsRequest{Filter: &fuelv1.FindFuelCardsRequest_Filter{Region: rec.PromotionID, Query: rec.Status}})
	return err
}

// handOffPromotionIDOrderAmendmentApproval writes records to acme.orders.v1.OrderAmendmentApprovalService.
type handOffPromotionIDOrderAmendmentApproval struct {
	client ordersv1.OrderAmendmentApprovalServiceClient
}

func (s handOffPromotionIDOrderAmendmentApproval) Deliver(ctx context.Context, rec handOffPromotionIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RejectOrderAmendment, &ordersv1.RejectOrderAmendmentRequest{OrderAmendmentId: rec.CorrelationID, Details: &ordersv1.RejectOrderAmendmentRequest_Details{Comment: rec.Status}, OrderAmendment: &ordersv1.OrderAmendment{OrderAmendmentId: rec.PromotionID}})
	return err
}

// handOffPromotionIDLogOnly only logs, for kinds no service takes yet.
type handOffPromotionIDLogOnly struct{}

func (handOffPromotionIDLogOnly) Deliver(ctx context.Context, rec handOffPromotionIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchHandOffPromotionID picks the writer of a kind and runs it.
func dispatchHandOffPromotionID(ctx context.Context, kind string, rec handOffPromotionIDRecord, conn grpc.ClientConnInterface) error {
	write := handOffPromotionIDLogOnly{}.Deliver
	switch kind {
	case "tenant-notification":
		write = handOffPromotionIDTenantNotification{client: identityv1.NewTenantNotificationServiceClient(conn)}.Deliver
	case "shopper-view-workflow":
		write = handOffPromotionIDShopperViewWorkflow{client: storefrontv1.NewShopperViewWorkflowServiceClient(conn)}.Deliver
	case "fuel-card-query":
		write = handOffPromotionIDFuelCardQuery{client: fuelv1.NewFuelCardQueryServiceClient(conn)}.Deliver
	case "order-amendment-approval":
		write = handOffPromotionIDOrderAmendmentApproval{client: ordersv1.NewOrderAmendmentApprovalServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
