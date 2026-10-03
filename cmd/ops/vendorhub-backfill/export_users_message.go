package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// exportUsersMessage reads acme.identity.v1.UserQueryService/FindUsers and hands what it keeps to the sink of its kind.
func exportUsersMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := identityv1.NewUserQueryServiceClient(conn)
	found, err := source.FindUsers(ctx, &identityv1.FindUsersRequest{OrderBy: "default-export-users-message"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.UserQueryService/FindUsers: %w", err)
	}
	rec := exportUsersMessageRecord{
		Message:       found.GetResult().GetMessage(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
	}
	sinks := map[string]exportUsersMessageTarget{
		"promotion-lifecycle":       exportUsersMessagePromotionLifecycle{client: promotionsv1.NewPromotionLifecycleServiceClient(conn)},
		"cart-workflow":             exportUsersMessageCartWorkflow{client: cartv1.NewCartWorkflowServiceClient(conn)},
		"product-variant-lifecycle": exportUsersMessageProductVariantLifecycle{client: catalogv1.NewProductVariantLifecycleServiceClient(conn)},
	}
	return routeExportUsersMessage(ctx, "promotion-lifecycle", rec, sinks)
}

// exportUsersMessageTarget is where exportUsersMessage hands each record.
type exportUsersMessageTarget interface {
	Push(ctx context.Context, rec exportUsersMessageRecord) error
}

// exportUsersMessageRecord is what exportUsersMessage keeps of each FindUsers response.
type exportUsersMessageRecord struct {
	Message       string
	CorrelationID string
}

// exportUsersMessagePromotionLifecycle writes records to acme.promotions.v1.PromotionLifecycleService.
type exportUsersMessagePromotionLifecycle struct {
	client promotionsv1.PromotionLifecycleServiceClient
}

func (s exportUsersMessagePromotionLifecycle) Push(ctx context.Context, rec exportUsersMessageRecord) error {
	_, err := s.client.GetPromotionLifecycle(ctx, &promotionsv1.GetPromotionLifecycleRequest{PromotionId: rec.CorrelationID})
	return err
}

// exportUsersMessageCartWorkflow writes records to acme.cart.v1.CartWorkflowService.
type exportUsersMessageCartWorkflow struct {
	client cartv1.CartWorkflowServiceClient
}

func (s exportUsersMessageCartWorkflow) Push(ctx context.Context, rec exportUsersMessageRecord) error {
	_, err := s.client.AdvanceCartWorkflow(ctx, &cartv1.AdvanceCartWorkflowRequest{Details: &cartv1.AdvanceCartWorkflowRequest_Details{Step: rec.CorrelationID}, Cart: &cartv1.Cart{Notes: rec.Message}})
	return err
}

// exportUsersMessageProductVariantLifecycle passes records to acme.catalog.v1.ProductVariantLifecycleService.
type exportUsersMessageProductVariantLifecycle struct {
	client catalogv1.ProductVariantLifecycleServiceClient
}

func (s exportUsersMessageProductVariantLifecycle) Push(ctx context.Context, rec exportUsersMessageRecord) error {
	_, err := s.client.SuspendProductVariant(ctx, &catalogv1.SuspendProductVariantRequest{Details: &catalogv1.SuspendProductVariantRequest_Details{ReasonCode: rec.Message}, ProductVariantId: rec.CorrelationID})
	return err
}

// routeExportUsersMessage hands a record to the sink registered for kind.
func routeExportUsersMessage(ctx context.Context, kind string, rec exportUsersMessageRecord, sinks map[string]exportUsersMessageTarget) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Push(ctx, rec)
}
