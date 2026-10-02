package main

import (
	"context"
	"fmt"

	appointmentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/appointments/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settlePatientMessage reads acme.patients.v1.PatientService/CreatePatient and hands what it keeps to the sink of its kind.
func settlePatientMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := patientsv1.NewPatientServiceClient(conn)
	got, err := source.CreatePatient(ctx, &patientsv1.CreatePatientRequest{RequestId: "current-settle-patient-message"})
	if err != nil {
		return fmt.Errorf("acme.patients.v1.PatientService/CreatePatient: %w", err)
	}
	entry := settlePatientMessageRecord{
		Message:       got.GetResult().GetMessage(),
		Status:        got.GetResult().GetStatus(),
		PatientID:     got.GetPatient().GetPatientId(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	sinks := map[string]settlePatientMessageDestination{
		"collection":                 settlePatientMessageCollection{client: merchandisingv1.NewCollectionServiceClient(conn)},
		"price-quote-calculation":    settlePatientMessagePriceQuoteCalculation{client: pricingv1.NewPriceQuoteCalculationServiceClient(conn)},
		"partner-webhook-validation": settlePatientMessagePartnerWebhookValidation{client: partnerapiv1.NewPartnerWebhookValidationServiceClient(conn)},
		"appointment":                settlePatientMessageAppointment{client: appointmentsv1.NewAppointmentServiceClient(conn)},
	}
	return routeSettlePatientMessage(ctx, "appointment", entry, sinks)
}

// settlePatientMessageDestination is where settlePatientMessage hands each record.
type settlePatientMessageDestination interface {
	Write(ctx context.Context, rec settlePatientMessageRecord) error
}

// settlePatientMessageRecord is what settlePatientMessage keeps of each CreatePatient response.
type settlePatientMessageRecord struct {
	Message       string
	Status        string
	PatientID     string
	CorrelationID string
}

// settlePatientMessageCollection sends records to acme.merchandising.v1.CollectionService.
type settlePatientMessageCollection struct {
	client merchandisingv1.CollectionServiceClient
}

func (s settlePatientMessageCollection) Write(ctx context.Context, rec settlePatientMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneCollection, &merchandisingv1.CloneCollectionRequest{Collection: &merchandisingv1.Collection{CollectionId: rec.CorrelationID}})
	return err
}

// settlePatientMessagePriceQuoteCalculation hands records to acme.pricing.v1.PriceQuoteCalculationService.
type settlePatientMessagePriceQuoteCalculation struct {
	client pricingv1.PriceQuoteCalculationServiceClient
}

func (s settlePatientMessagePriceQuoteCalculation) Write(ctx context.Context, rec settlePatientMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ComparePriceQuoteOptions, &pricingv1.ComparePriceQuoteOptionsRequest{Details: &pricingv1.ComparePriceQuoteOptionsRequest_Details{CurrencyCode: rec.CorrelationID}, Reason: rec.Status})
	return err
}

// settlePatientMessagePartnerWebhookValidation passes records to acme.partnerapi.v1.PartnerWebhookValidationService.
type settlePatientMessagePartnerWebhookValidation struct {
	client partnerapiv1.PartnerWebhookValidationServiceClient
}

func (s settlePatientMessagePartnerWebhookValidation) Write(ctx context.Context, rec settlePatientMessageRecord) error {
	_, err := s.client.NormalizePartnerWebhook(ctx, &partnerapiv1.NormalizePartnerWebhookRequest{PartnerWebhookId: rec.CorrelationID, Details: &partnerapiv1.NormalizePartnerWebhookRequest_Details{Locale: rec.Status}})
	return err
}

// settlePatientMessageAppointment writes records to acme.appointments.v1.AppointmentService.
type settlePatientMessageAppointment struct {
	client appointmentsv1.AppointmentServiceClient
}

func (s settlePatientMessageAppointment) Write(ctx context.Context, rec settlePatientMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListAppointments, &appointmentsv1.ListAppointmentsRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// routeSettlePatientMessage hands a record to the sink registered for kind.
func routeSettlePatientMessage(ctx context.Context, kind string, rec settlePatientMessageRecord, sinks map[string]settlePatientMessageDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
