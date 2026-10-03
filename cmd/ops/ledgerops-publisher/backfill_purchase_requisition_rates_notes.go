package main

import (
	"context"
	"fmt"

	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	procurementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/procurement/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillPurchaseRequisitionRatesNotes reads acme.procurement.v1.PurchaseRequisitionCalculationService/GetPurchaseRequisitionRates and hands what it keeps to the sink of its kind.
func backfillPurchaseRequisitionRatesNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := procurementv1.NewPurchaseRequisitionCalculationServiceClient(conn)
	got, err := origin.GetPurchaseRequisitionRates(ctx, &procurementv1.GetPurchaseRequisitionRatesRequest{PurchaseRequisitionId: "current-backfill-purchase-requisition-rates-notes"})
	if err != nil {
		return fmt.Errorf("acme.procurement.v1.PurchaseRequisitionCalculationService/GetPurchaseRequisitionRates: %w", err)
	}
	row := backfillPurchaseRequisitionRatesNotesRecord{
		Notes:                 got.GetPurchaseRequisition().GetNotes(),
		PurchaseRequisitionID: got.GetPurchaseRequisition().GetPurchaseRequisitionId(),
		Status:                got.GetResult().GetStatus(),
	}
	sinks := map[string]backfillPurchaseRequisitionRatesNotesWriter{
		"seller-payout-schedule-lifecycle": backfillPurchaseRequisitionRatesNotesSellerPayoutScheduleLifecycle{client: sellersv1.NewSellerPayoutScheduleLifecycleServiceClient(conn)},
		"payment-calculation":              backfillPurchaseRequisitionRatesNotesPaymentCalculation{client: paymentsv1.NewPaymentCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "payment-calculation" {
			continue
		}
		if err := sink.Send(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// backfillPurchaseRequisitionRatesNotesWriter is where backfillPurchaseRequisitionRatesNotes hands each record.
type backfillPurchaseRequisitionRatesNotesWriter interface {
	Send(ctx context.Context, rec backfillPurchaseRequisitionRatesNotesRecord) error
}

// backfillPurchaseRequisitionRatesNotesRecord is what backfillPurchaseRequisitionRatesNotes keeps of each GetPurchaseRequisitionRates response.
type backfillPurchaseRequisitionRatesNotesRecord struct {
	Notes                 string
	PurchaseRequisitionID string
	Status                string
}

// backfillPurchaseRequisitionRatesNotesSellerPayoutScheduleLifecycle writes records to acme.sellers.v1.SellerPayoutScheduleLifecycleService.
type backfillPurchaseRequisitionRatesNotesSellerPayoutScheduleLifecycle struct {
	client sellersv1.SellerPayoutScheduleLifecycleServiceClient
}

func (s backfillPurchaseRequisitionRatesNotesSellerPayoutScheduleLifecycle) Send(ctx context.Context, rec backfillPurchaseRequisitionRatesNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuspendSellerPayoutSchedule, &sellersv1.SuspendSellerPayoutScheduleRequest{Details: &sellersv1.SuspendSellerPayoutScheduleRequest_Details{ReasonCode: rec.Notes}})
	return err
}

// backfillPurchaseRequisitionRatesNotesPaymentCalculation passes records to acme.payments.v1.PaymentCalculationService.
type backfillPurchaseRequisitionRatesNotesPaymentCalculation struct {
	client paymentsv1.PaymentCalculationServiceClient
}

func (s backfillPurchaseRequisitionRatesNotesPaymentCalculation) Send(ctx context.Context, rec backfillPurchaseRequisitionRatesNotesRecord) error {
	_, err := s.client.RecalculatePayments(ctx, &paymentsv1.RecalculatePaymentsRequest{Details: &paymentsv1.RecalculatePaymentsRequest_Details{CurrencyCode: rec.Status}})
	return err
}
