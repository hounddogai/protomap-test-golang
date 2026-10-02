package main

import (
	"context"
	"fmt"
	"os"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"google.golang.org/grpc"
)

// relayShopperViewWorkflowCode reads acme.storefront.v1.ShopperViewWorkflowService/PauseShopperViewWorkflow and hands what it keeps to the sink of its kind.
func relayShopperViewWorkflowCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := storefrontv1.NewShopperViewWorkflowServiceClient(conn)
	got, err := source.PauseShopperViewWorkflow(ctx, &storefrontv1.PauseShopperViewWorkflowRequest{ShopperViewId: "primary-relay-shopper-view-workflow-code"})
	if err != nil {
		return fmt.Errorf("acme.storefront.v1.ShopperViewWorkflowService/PauseShopperViewWorkflow: %w", err)
	}
	row := relayShopperViewWorkflowCodeRecord{
		Code: got.GetShopperView().GetCode(),
		Name: got.GetShopperView().GetName(),
	}
	sinks := map[string]relayShopperViewWorkflowCodeWriter{
		"partner-order-integration": relayShopperViewWorkflowCodePartnerOrderIntegration{client: partnerapiv1.NewPartnerOrderIntegrationServiceClient(conn)},
		"checkout-session":          relayShopperViewWorkflowCodeCheckoutSession{client: checkoutv1.NewCheckoutSessionServiceClient(conn)},
		"gift-card":                 relayShopperViewWorkflowCodeGiftCard{client: giftcardsv1.NewGiftCardServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("RELAY_SHOPPER_VIEW_WORKFLOW_CODE_TARGET")]
	if !ok {
		return nil
	}
	return sink.Push(ctx, row)
}

// relayShopperViewWorkflowCodeWriter is where relayShopperViewWorkflowCode hands each record.
type relayShopperViewWorkflowCodeWriter interface {
	Push(ctx context.Context, rec relayShopperViewWorkflowCodeRecord) error
}

// relayShopperViewWorkflowCodeRecord is what relayShopperViewWorkflowCode keeps of each PauseShopperViewWorkflow response.
type relayShopperViewWorkflowCodeRecord struct {
	Code string
	Name string
}

// relayShopperViewWorkflowCodePartnerOrderIntegration passes records to acme.partnerapi.v1.PartnerOrderIntegrationService.
type relayShopperViewWorkflowCodePartnerOrderIntegration struct {
	client partnerapiv1.PartnerOrderIntegrationServiceClient
}

func (s relayShopperViewWorkflowCodePartnerOrderIntegration) Push(ctx context.Context, rec relayShopperViewWorkflowCodeRecord) error {
	_, err := s.client.ListPartnerOrderSources(ctx, &partnerapiv1.ListPartnerOrderSourcesRequest{OrderBy: rec.Code})
	return err
}

// relayShopperViewWorkflowCodeCheckoutSession sends records to acme.checkout.v1.CheckoutSessionService.
type relayShopperViewWorkflowCodeCheckoutSession struct {
	client checkoutv1.CheckoutSessionServiceClient
}

func (s relayShopperViewWorkflowCodeCheckoutSession) Push(ctx context.Context, rec relayShopperViewWorkflowCodeRecord) error {
	_, err := s.client.ListCheckoutSessions(ctx, &checkoutv1.ListCheckoutSessionsRequest{Page: &commonv1.PageRequest{PageToken: rec.Name}, OrderBy: rec.Code})
	return err
}

// relayShopperViewWorkflowCodeGiftCard writes records to acme.giftcards.v1.GiftCardService.
type relayShopperViewWorkflowCodeGiftCard struct {
	client giftcardsv1.GiftCardServiceClient
}

func (s relayShopperViewWorkflowCodeGiftCard) Push(ctx context.Context, rec relayShopperViewWorkflowCodeRecord) error {
	_, err := s.client.UpdateGiftCard(ctx, &giftcardsv1.UpdateGiftCardRequest{GiftCard: &giftcardsv1.GiftCard{CurrencyCode: rec.Name}})
	return err
}
