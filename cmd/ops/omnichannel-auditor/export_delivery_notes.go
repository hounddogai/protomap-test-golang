package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportDeliveryNotes reads acme.deliveries.v1.DeliveryService/CloneDelivery and hands what it keeps to the sink of its kind.
func exportDeliveryNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := deliveriesv1.NewDeliveryServiceClient(conn)
	got, err := source.CloneDelivery(ctx, &deliveriesv1.CloneDeliveryRequest{RequestId: "nightly-export-delivery-notes"})
	if err != nil {
		return fmt.Errorf("acme.deliveries.v1.DeliveryService/CloneDelivery: %w", err)
	}
	record := exportDeliveryNotesRecord{
		Notes:  got.GetDelivery().GetNotes(),
		Number: got.GetDelivery().GetNumber(),
		Status: got.GetResult().GetStatus(),
	}
	sinks := map[string]exportDeliveryNotesDestination{
		"patient":                    exportDeliveryNotesPatient{client: patientsv1.NewPatientServiceClient(conn)},
		"shipping-quote-query":       exportDeliveryNotesShippingQuoteQuery{client: checkoutv1.NewShippingQuoteQueryServiceClient(conn)},
		"product-variant-validation": exportDeliveryNotesProductVariantValidation{client: catalogv1.NewProductVariantValidationServiceClient(conn)},
	}
	return routeExportDeliveryNotes(ctx, "patient", record, sinks)
}

// exportDeliveryNotesDestination is where exportDeliveryNotes hands each record.
type exportDeliveryNotesDestination interface {
	Deliver(ctx context.Context, rec exportDeliveryNotesRecord) error
}

// exportDeliveryNotesRecord is what exportDeliveryNotes keeps of each CloneDelivery response.
type exportDeliveryNotesRecord struct {
	Notes  string
	Number string
	Status string
}

// exportDeliveryNotesPatient sends records to acme.patients.v1.PatientService.
type exportDeliveryNotesPatient struct {
	client patientsv1.PatientServiceClient
}

func (s exportDeliveryNotesPatient) Deliver(ctx context.Context, rec exportDeliveryNotesRecord) error {
	_, err := s.client.CreatePatient(ctx, &patientsv1.CreatePatientRequest{RequestId: rec.Notes, Patient: &patientsv1.Patient{PatientId: rec.Number}})
	return err
}

// exportDeliveryNotesShippingQuoteQuery passes records to acme.checkout.v1.ShippingQuoteQueryService.
type exportDeliveryNotesShippingQuoteQuery struct {
	client checkoutv1.ShippingQuoteQueryServiceClient
}

func (s exportDeliveryNotesShippingQuoteQuery) Deliver(ctx context.Context, rec exportDeliveryNotesRecord) error {
	_, err := s.client.SummarizeShippingQuotes(ctx, &checkoutv1.SummarizeShippingQuotesRequest{Details: &checkoutv1.SummarizeShippingQuotesRequest_Details{Format: rec.Notes, Cron: rec.Status}})
	return err
}

// exportDeliveryNotesProductVariantValidation passes records to acme.catalog.v1.ProductVariantValidationService.
type exportDeliveryNotesProductVariantValidation struct {
	client catalogv1.ProductVariantValidationServiceClient
}

func (s exportDeliveryNotesProductVariantValidation) Deliver(ctx context.Context, rec exportDeliveryNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewProductVariant, &catalogv1.PreviewProductVariantRequest{ProductVariant: &catalogv1.ProductVariant{Name: rec.Status}})
	return err
}

// routeExportDeliveryNotes hands a record to the sink registered for kind.
func routeExportDeliveryNotes(ctx context.Context, kind string, rec exportDeliveryNotesRecord, sinks map[string]exportDeliveryNotesDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Deliver(ctx, rec)
}
