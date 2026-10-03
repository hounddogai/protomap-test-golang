package main

import (
	"context"
	"fmt"

	invoicingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/invoicing/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncShipmentCode reads acme.shipping.v1.ShipmentCalculationService/SimulateShipment and hands what it keeps to the sink of its kind.
func syncShipmentCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := shippingv1.NewShipmentCalculationServiceClient(conn)
	reply, err := origin.SimulateShipment(ctx, &shippingv1.SimulateShipmentRequest{ShipmentId: "main-sync-shipment-code"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ShipmentCalculationService/SimulateShipment: %w", err)
	}
	entry := syncShipmentCodeRecord{
		CurrencyCode:  reply.GetBreakdown().GetCurrencyCode(),
		CorrelationID: reply.GetResult().GetCorrelationId(),
	}
	registry := map[string]syncShipmentCodeTarget{}
	for _, entry := range []struct {
		kind string
		sink syncShipmentCodeTarget
	}{
		{"payout-sync", syncShipmentCodePayoutSync{client: paymentsv1.NewPayoutSyncServiceClient(conn)}},
		{"invoice-batch-calculation", syncShipmentCodeInvoiceBatchCalculation{client: invoicingv1.NewInvoiceBatchCalculationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["payout-sync"].Deliver(ctx, entry)
}

// syncShipmentCodeTarget is where syncShipmentCode hands each record.
type syncShipmentCodeTarget interface {
	Deliver(ctx context.Context, rec syncShipmentCodeRecord) error
}

// syncShipmentCodeRecord is what syncShipmentCode keeps of each SimulateShipment response.
type syncShipmentCodeRecord struct {
	CurrencyCode  string
	CorrelationID string
}

// syncShipmentCodePayoutSync hands records to acme.payments.v1.PayoutSyncService.
type syncShipmentCodePayoutSync struct {
	client paymentsv1.PayoutSyncServiceClient
}

func (s syncShipmentCodePayoutSync) Deliver(ctx context.Context, rec syncShipmentCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.PullPayouts, &paymentsv1.PullPayoutsRequest{Details: &paymentsv1.PullPayoutsRequest_Details{Checksum: rec.CorrelationID}})
	return err
}

// syncShipmentCodeInvoiceBatchCalculation writes records to acme.invoicing.v1.InvoiceBatchCalculationService.
type syncShipmentCodeInvoiceBatchCalculation struct {
	client invoicingv1.InvoiceBatchCalculationServiceClient
}

func (s syncShipmentCodeInvoiceBatchCalculation) Deliver(ctx context.Context, rec syncShipmentCodeRecord) error {
	_, err := s.client.ExplainInvoiceBatchCalculation(ctx, &invoicingv1.ExplainInvoiceBatchCalculationRequest{InvoiceBatch: &invoicingv1.InvoiceBatch{InvoiceBatchId: rec.CurrencyCode}})
	return err
}
