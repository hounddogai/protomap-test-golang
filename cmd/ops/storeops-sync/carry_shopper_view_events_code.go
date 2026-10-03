package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryShopperViewEventsCode reads acme.storefront.v1.ShopperViewIntegrationService/ReplayShopperViewEvents and hands what it keeps to the sink of its kind.
func carryShopperViewEventsCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := storefrontv1.NewShopperViewIntegrationServiceClient(conn)
	got, err := source.ReplayShopperViewEvents(ctx, &storefrontv1.ReplayShopperViewEventsRequest{Reason: "live-carry-shopper-view-events-code"})
	if err != nil {
		return fmt.Errorf("acme.storefront.v1.ShopperViewIntegrationService/ReplayShopperViewEvents: %w", err)
	}
	entry := carryShopperViewEventsCodeRecord{
		Code:          got.GetShopperView().GetCode(),
		Status:        got.GetResult().GetStatus(),
		Message:       got.GetOutcome().GetMessage(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	return dispatchCarryShopperViewEventsCode(ctx, "payment-instrument-calculation", entry, conn)
}

// carryShopperViewEventsCodeTarget is where carryShopperViewEventsCode hands each record.
type carryShopperViewEventsCodeTarget interface {
	Apply(ctx context.Context, rec carryShopperViewEventsCodeRecord) error
}

// carryShopperViewEventsCodeRecord is what carryShopperViewEventsCode keeps of each ReplayShopperViewEvents response.
type carryShopperViewEventsCodeRecord struct {
	Code          string
	Status        string
	Message       string
	CorrelationID string
}

// carryShopperViewEventsCodePaymentInstrumentCalculation passes records to acme.payments.v1.PaymentInstrumentCalculationService.
type carryShopperViewEventsCodePaymentInstrumentCalculation struct {
	client paymentsv1.PaymentInstrumentCalculationServiceClient
}

func (s carryShopperViewEventsCodePaymentInstrumentCalculation) Apply(ctx context.Context, rec carryShopperViewEventsCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.EstimatePaymentInstrument, &paymentsv1.EstimatePaymentInstrumentRequest{Reason: rec.CorrelationID, PaymentInstrument: &paymentsv1.PaymentInstrument{CurrencyCode: rec.Status}, PaymentInstrumentId: rec.Code})
	return err
}

// carryShopperViewEventsCodeCryptoKey sends records to acme.keymanagement.v1.CryptoKeyService.
type carryShopperViewEventsCodeCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s carryShopperViewEventsCodeCryptoKey) Apply(ctx context.Context, rec carryShopperViewEventsCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchCryptoKeys, &keymanagementv1.SearchCryptoKeysRequest{Page: &commonv1.PageRequest{PageToken: rec.Code}})
	return err
}

// carryShopperViewEventsCodeLogOnly only logs, for kinds no service takes yet.
type carryShopperViewEventsCodeLogOnly struct{}

func (carryShopperViewEventsCodeLogOnly) Apply(ctx context.Context, rec carryShopperViewEventsCodeRecord) error {
	slog.InfoContext(ctx, "no sink for record", "code", rec.Code)
	return nil
}

// dispatchCarryShopperViewEventsCode picks the writer of a kind and runs it.
func dispatchCarryShopperViewEventsCode(ctx context.Context, kind string, rec carryShopperViewEventsCodeRecord, conn grpc.ClientConnInterface) error {
	write := carryShopperViewEventsCodeLogOnly{}.Apply
	switch kind {
	case "payment-instrument-calculation":
		write = carryShopperViewEventsCodePaymentInstrumentCalculation{client: paymentsv1.NewPaymentInstrumentCalculationServiceClient(conn)}.Apply
	case "crypto-key":
		write = carryShopperViewEventsCodeCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)}.Apply
	}
	return write(ctx, rec)
}
