package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagatePendingShippingQuotesStatus reads acme.checkout.v1.ShippingQuoteApprovalService/ListPendingShippingQuotes and hands what it keeps to the sink of its kind.
func propagatePendingShippingQuotesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := checkoutv1.NewShippingQuoteApprovalServiceClient(conn)
	found, err := reader.ListPendingShippingQuotes(ctx, &checkoutv1.ListPendingShippingQuotesRequest{OrderBy: "nightly-propagate-pending-shipping-quotes-status"})
	if err != nil {
		return fmt.Errorf("acme.checkout.v1.ShippingQuoteApprovalService/ListPendingShippingQuotes: %w", err)
	}
	entry := propagatePendingShippingQuotesStatusRecord{
		Status:        found.GetResult().GetStatus(),
		NextPageToken: found.GetPageInfo().GetNextPageToken(),
	}
	sinks := []propagatePendingShippingQuotesStatusSink{
		propagatePendingShippingQuotesStatusCustomerSegmentImport{client: customersv1.NewCustomerSegmentImportServiceClient(conn)},
		propagatePendingShippingQuotesStatusGiftCardBatchValidation{client: giftcardsv1.NewGiftCardBatchValidationServiceClient(conn)},
		propagatePendingShippingQuotesStatusPatientCalculation{client: patientsv1.NewPatientCalculationServiceClient(conn)},
		propagatePendingShippingQuotesStatusManifestSync{client: shippingv1.NewManifestSyncServiceClient(conn)},
	}
	return sinks[1].Apply(ctx, entry)
}

// propagatePendingShippingQuotesStatusSink is where propagatePendingShippingQuotesStatus hands each record.
type propagatePendingShippingQuotesStatusSink interface {
	Apply(ctx context.Context, rec propagatePendingShippingQuotesStatusRecord) error
}

// propagatePendingShippingQuotesStatusRecord is what propagatePendingShippingQuotesStatus keeps of each ListPendingShippingQuotes response.
type propagatePendingShippingQuotesStatusRecord struct {
	Status        string
	NextPageToken string
}

// propagatePendingShippingQuotesStatusCustomerSegmentImport hands records to acme.customers.v1.CustomerSegmentImportService.
type propagatePendingShippingQuotesStatusCustomerSegmentImport struct {
	client customersv1.CustomerSegmentImportServiceClient
}

func (s propagatePendingShippingQuotesStatusCustomerSegmentImport) Apply(ctx context.Context, rec propagatePendingShippingQuotesStatusRecord) error {
	_, err := s.client.CancelCustomerSegmentImport(ctx, &customersv1.CancelCustomerSegmentImportRequest{CustomerSegmentId: rec.Status, Reason: rec.NextPageToken})
	return err
}

// propagatePendingShippingQuotesStatusGiftCardBatchValidation passes records to acme.giftcards.v1.GiftCardBatchValidationService.
type propagatePendingShippingQuotesStatusGiftCardBatchValidation struct {
	client giftcardsv1.GiftCardBatchValidationServiceClient
}

func (s propagatePendingShippingQuotesStatusGiftCardBatchValidation) Apply(ctx context.Context, rec propagatePendingShippingQuotesStatusRecord) error {
	_, err := s.client.ValidateGiftCardBatch(ctx, &giftcardsv1.ValidateGiftCardBatchRequest{GiftCardBatch: &giftcardsv1.GiftCardBatch{Number: rec.Status}})
	return err
}

// propagatePendingShippingQuotesStatusPatientCalculation writes records to acme.patients.v1.PatientCalculationService.
type propagatePendingShippingQuotesStatusPatientCalculation struct {
	client patientsv1.PatientCalculationServiceClient
}

func (s propagatePendingShippingQuotesStatusPatientCalculation) Apply(ctx context.Context, rec propagatePendingShippingQuotesStatusRecord) error {
	_, err := s.client.CalculatePatient(ctx, &patientsv1.CalculatePatientRequest{Reason: rec.Status})
	return err
}

// propagatePendingShippingQuotesStatusManifestSync passes records to acme.shipping.v1.ManifestSyncService.
type propagatePendingShippingQuotesStatusManifestSync struct {
	client shippingv1.ManifestSyncServiceClient
}

func (s propagatePendingShippingQuotesStatusManifestSync) Apply(ctx context.Context, rec propagatePendingShippingQuotesStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SyncManifests, &shippingv1.SyncManifestsRequest{Manifest: &shippingv1.Manifest{Notes: rec.Status}})
	return err
}
