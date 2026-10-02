package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyProductVariantName reads acme.catalog.v1.ProductVariantApprovalService/SubmitProductVariant and hands what it keeps to the sink of its kind.
func copyProductVariantName(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewProductVariantApprovalServiceClient(conn)
	found, err := reader.SubmitProductVariant(ctx, &catalogv1.SubmitProductVariantRequest{ProductVariantId: "primary-copy-product-variant-name"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductVariantApprovalService/SubmitProductVariant: %w", err)
	}
	entry := copyProductVariantNameRecord{
		Name:        found.GetProductVariant().GetName(),
		Message:     found.GetResult().GetMessage(),
		ReferenceID: found.GetOutcome().GetReferenceId(),
	}
	registry := map[string]copyProductVariantNameWriter{}
	for _, entry := range []struct {
		kind string
		sink copyProductVariantNameWriter
	}{
		{"api-credential-notification", copyProductVariantNameAPICredentialNotification{client: identityv1.NewApiCredentialNotificationServiceClient(conn)}},
		{"pick-list-approval", copyProductVariantNamePickListApproval{client: warehousingv1.NewPickListApprovalServiceClient(conn)}},
		{"payment-intent-approval", copyProductVariantNamePaymentIntentApproval{client: checkoutv1.NewPaymentIntentApprovalServiceClient(conn)}},
		{"price-quote-calculation", copyProductVariantNamePriceQuoteCalculation{client: pricingv1.NewPriceQuoteCalculationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["payment-intent-approval"].Deliver(ctx, entry)
}

// copyProductVariantNameWriter is where copyProductVariantName hands each record.
type copyProductVariantNameWriter interface {
	Deliver(ctx context.Context, rec copyProductVariantNameRecord) error
}

// copyProductVariantNameRecord is what copyProductVariantName keeps of each SubmitProductVariant response.
type copyProductVariantNameRecord struct {
	Name        string
	Message     string
	ReferenceID string
}

// copyProductVariantNameAPICredentialNotification passes records to acme.identity.v1.ApiCredentialNotificationService.
type copyProductVariantNameAPICredentialNotification struct {
	client identityv1.ApiCredentialNotificationServiceClient
}

func (s copyProductVariantNameAPICredentialNotification) Deliver(ctx context.Context, rec copyProductVariantNameRecord) error {
	_, err := s.client.GetApiCredentialPreferences(ctx, &identityv1.GetApiCredentialPreferencesRequest{ApiCredentialId: rec.Message})
	return err
}

// copyProductVariantNamePickListApproval sends records to acme.warehousing.v1.PickListApprovalService.
type copyProductVariantNamePickListApproval struct {
	client warehousingv1.PickListApprovalServiceClient
}

func (s copyProductVariantNamePickListApproval) Deliver(ctx context.Context, rec copyProductVariantNameRecord) error {
	_, err := s.client.EscalatePickList(ctx, &warehousingv1.EscalatePickListRequest{PickListId: rec.ReferenceID, PickList: &warehousingv1.PickList{PickListId: rec.Name}, Details: &warehousingv1.EscalatePickListRequest_Details{Comment: rec.Message}})
	return err
}

// copyProductVariantNamePaymentIntentApproval writes records to acme.checkout.v1.PaymentIntentApprovalService.
type copyProductVariantNamePaymentIntentApproval struct {
	client checkoutv1.PaymentIntentApprovalServiceClient
}

func (s copyProductVariantNamePaymentIntentApproval) Deliver(ctx context.Context, rec copyProductVariantNameRecord) error {
	_, err := s.client.EscalatePaymentIntent(ctx, &checkoutv1.EscalatePaymentIntentRequest{Details: &checkoutv1.EscalatePaymentIntentRequest_Details{ApproverEmail: rec.Name, Comment: rec.Message}, PaymentIntent: &checkoutv1.PaymentIntent{Subject: rec.ReferenceID}})
	return err
}

// copyProductVariantNamePriceQuoteCalculation hands records to acme.pricing.v1.PriceQuoteCalculationService.
type copyProductVariantNamePriceQuoteCalculation struct {
	client pricingv1.PriceQuoteCalculationServiceClient
}

func (s copyProductVariantNamePriceQuoteCalculation) Deliver(ctx context.Context, rec copyProductVariantNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculatePriceQuote, &pricingv1.CalculatePriceQuoteRequest{PriceQuote: &pricingv1.PriceQuote{Number: rec.Name}})
	return err
}
