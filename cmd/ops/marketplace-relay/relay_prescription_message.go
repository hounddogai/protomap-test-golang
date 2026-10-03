package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	prescriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/prescriptions/v1"
	"google.golang.org/grpc"
)

// relayPrescriptionMessage reads acme.prescriptions.v1.PrescriptionService/DeletePrescription and hands what it keeps to the sink of its kind.
func relayPrescriptionMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := prescriptionsv1.NewPrescriptionServiceClient(conn)
	got, err := reader.DeletePrescription(ctx, &prescriptionsv1.DeletePrescriptionRequest{Reason: "primary-relay-prescription-message"})
	if err != nil {
		return fmt.Errorf("acme.prescriptions.v1.PrescriptionService/DeletePrescription: %w", err)
	}
	rec := relayPrescriptionMessageRecord{
		Message: got.GetResult().GetMessage(),
		Status:  got.GetResult().GetStatus(),
	}
	sinks := map[string]relayPrescriptionMessageDestination{
		"payment-instrument-approval": relayPrescriptionMessagePaymentInstrumentApproval{client: paymentsv1.NewPaymentInstrumentApprovalServiceClient(conn)},
		"dispute-import":              relayPrescriptionMessageDisputeImport{client: paymentsv1.NewDisputeImportServiceClient(conn)},
		"user-query":                  relayPrescriptionMessageUserQuery{client: identityv1.NewUserQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "dispute-import" {
			continue
		}
		if err := sink.Apply(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// relayPrescriptionMessageDestination is where relayPrescriptionMessage hands each record.
type relayPrescriptionMessageDestination interface {
	Apply(ctx context.Context, rec relayPrescriptionMessageRecord) error
}

// relayPrescriptionMessageRecord is what relayPrescriptionMessage keeps of each DeletePrescription response.
type relayPrescriptionMessageRecord struct {
	Message string
	Status  string
}

// relayPrescriptionMessagePaymentInstrumentApproval writes records to acme.payments.v1.PaymentInstrumentApprovalService.
type relayPrescriptionMessagePaymentInstrumentApproval struct {
	client paymentsv1.PaymentInstrumentApprovalServiceClient
}

func (s relayPrescriptionMessagePaymentInstrumentApproval) Apply(ctx context.Context, rec relayPrescriptionMessageRecord) error {
	_, err := s.client.DelegatePaymentInstrumentApproval(ctx, &paymentsv1.DelegatePaymentInstrumentApprovalRequest{Details: &paymentsv1.DelegatePaymentInstrumentApprovalRequest_Details{ApproverEmail: rec.Message}})
	return err
}

// relayPrescriptionMessageDisputeImport sends records to acme.payments.v1.DisputeImportService.
type relayPrescriptionMessageDisputeImport struct {
	client paymentsv1.DisputeImportServiceClient
}

func (s relayPrescriptionMessageDisputeImport) Apply(ctx context.Context, rec relayPrescriptionMessageRecord) error {
	_, err := s.client.GetDisputeImportStatus(ctx, &paymentsv1.GetDisputeImportStatusRequest{DisputeId: rec.Message})
	return err
}

// relayPrescriptionMessageUserQuery sends records to acme.identity.v1.UserQueryService.
type relayPrescriptionMessageUserQuery struct {
	client identityv1.UserQueryServiceClient
}

func (s relayPrescriptionMessageUserQuery) Apply(ctx context.Context, rec relayPrescriptionMessageRecord) error {
	_, err := s.client.CountUsers(ctx, &identityv1.CountUsersRequest{Filter: &identityv1.CountUsersRequest_Filter{OwnerId: rec.Status}})
	return err
}
