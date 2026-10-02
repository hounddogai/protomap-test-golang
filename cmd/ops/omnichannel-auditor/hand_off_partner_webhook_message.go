package main

import (
	"context"
	"fmt"

	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffPartnerWebhookMessage reads acme.partnerapi.v1.PartnerWebhookApprovalService/RecallPartnerWebhook and hands what it keeps to acme.patients.v1.PatientCalculationService.
func handOffPartnerWebhookMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := partnerapiv1.NewPartnerWebhookApprovalServiceClient(conn)
	found, err := upstream.RecallPartnerWebhook(ctx, &partnerapiv1.RecallPartnerWebhookRequest{PartnerWebhookId: "default-hand-off-partner-webhook-message"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerWebhookApprovalService/RecallPartnerWebhook: %w", err)
	}
	row := handOffPartnerWebhookMessageRecord{
		Message:       found.GetResult().GetMessage(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Status:        text.Normalize(found.GetOutcome().GetStatus()),
		Source:        found.GetPartnerWebhook().GetSource(),
	}
	return handOffPartnerWebhookMessagePatientCalculation{client: patientsv1.NewPatientCalculationServiceClient(conn)}.Push(ctx, row)
}

// handOffPartnerWebhookMessageRecord is what handOffPartnerWebhookMessage keeps of each RecallPartnerWebhook response.
type handOffPartnerWebhookMessageRecord struct {
	Message       string
	CorrelationID string
	Status        string
	Source        string
}

// handOffPartnerWebhookMessagePatientCalculation passes records to acme.patients.v1.PatientCalculationService.
type handOffPartnerWebhookMessagePatientCalculation struct {
	client patientsv1.PatientCalculationServiceClient
}

func (s handOffPartnerWebhookMessagePatientCalculation) Push(ctx context.Context, rec handOffPartnerWebhookMessageRecord) error {
	_, err := s.client.EstimatePatient(ctx, &patientsv1.EstimatePatientRequest{Details: &patientsv1.EstimatePatientRequest_Details{CurrencyCode: rec.Message}, Reason: rec.CorrelationID})
	return err
}
