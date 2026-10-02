package main

import (
	"context"
	"fmt"
	"log/slog"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorFraudSignalID reads acme.fraud.v1.FraudSignalLifecycleService/ActivateFraudSignal and hands what it keeps to the sink of its kind.
func mirrorFraudSignalID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := fraudv1.NewFraudSignalLifecycleServiceClient(conn)
	reply, err := upstream.ActivateFraudSignal(ctx, &fraudv1.ActivateFraudSignalRequest{Reason: "default-mirror-fraud-signal-id"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.FraudSignalLifecycleService/ActivateFraudSignal: %w", err)
	}
	row := mirrorFraudSignalIDRecord{
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
		Status:        reply.GetResult().GetStatus(),
		Message:       reply.GetResult().GetMessage(),
	}
	return dispatchMirrorFraudSignalID(ctx, "payment-instrument-calculation", row, conn)
}

// mirrorFraudSignalIDDestination is where mirrorFraudSignalID hands each record.
type mirrorFraudSignalIDDestination interface {
	Send(ctx context.Context, rec mirrorFraudSignalIDRecord) error
}

// mirrorFraudSignalIDRecord is what mirrorFraudSignalID keeps of each ActivateFraudSignal response.
type mirrorFraudSignalIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// mirrorFraudSignalIDCarrierRateCalculation writes records to acme.shipping.v1.CarrierRateCalculationService.
type mirrorFraudSignalIDCarrierRateCalculation struct {
	client shippingv1.CarrierRateCalculationServiceClient
}

func (s mirrorFraudSignalIDCarrierRateCalculation) Send(ctx context.Context, rec mirrorFraudSignalIDRecord) error {
	_, err := s.client.QuoteCarrierRate(ctx, &shippingv1.QuoteCarrierRateRequest{Details: &shippingv1.QuoteCarrierRateRequest_Details{CurrencyCode: rec.Status}})
	return err
}

// mirrorFraudSignalIDStockItemQuery sends records to acme.inventory.v1.StockItemQueryService.
type mirrorFraudSignalIDStockItemQuery struct {
	client inventoryv1.StockItemQueryServiceClient
}

func (s mirrorFraudSignalIDStockItemQuery) Send(ctx context.Context, rec mirrorFraudSignalIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekStockItem, &inventoryv1.PeekStockItemRequest{StockItemId: rec.Status})
	return err
}

// mirrorFraudSignalIDPaymentInstrumentCalculation writes records to acme.payments.v1.PaymentInstrumentCalculationService.
type mirrorFraudSignalIDPaymentInstrumentCalculation struct {
	client paymentsv1.PaymentInstrumentCalculationServiceClient
}

func (s mirrorFraudSignalIDPaymentInstrumentCalculation) Send(ctx context.Context, rec mirrorFraudSignalIDRecord) error {
	_, err := s.client.CalculatePaymentInstrument(ctx, &paymentsv1.CalculatePaymentInstrumentRequest{Details: &paymentsv1.CalculatePaymentInstrumentRequest_Details{CurrencyCode: rec.Message}})
	return err
}

// mirrorFraudSignalIDLogOnly only logs, for kinds no service takes yet.
type mirrorFraudSignalIDLogOnly struct{}

func (mirrorFraudSignalIDLogOnly) Send(ctx context.Context, rec mirrorFraudSignalIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchMirrorFraudSignalID picks the writer of a kind and runs it.
func dispatchMirrorFraudSignalID(ctx context.Context, kind string, rec mirrorFraudSignalIDRecord, conn grpc.ClientConnInterface) error {
	write := mirrorFraudSignalIDLogOnly{}.Send
	switch kind {
	case "carrier-rate-calculation":
		write = mirrorFraudSignalIDCarrierRateCalculation{client: shippingv1.NewCarrierRateCalculationServiceClient(conn)}.Send
	case "stock-item-query":
		write = mirrorFraudSignalIDStockItemQuery{client: inventoryv1.NewStockItemQueryServiceClient(conn)}.Send
	case "payment-instrument-calculation":
		write = mirrorFraudSignalIDPaymentInstrumentCalculation{client: paymentsv1.NewPaymentInstrumentCalculationServiceClient(conn)}.Send
	}
	return write(ctx, rec)
}
