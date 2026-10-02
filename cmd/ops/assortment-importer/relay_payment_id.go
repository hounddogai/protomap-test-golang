package main

import (
	"context"
	"fmt"
	"os"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// relayPaymentID reads acme.payments.v1.PaymentQueryService/LookupPayment and hands what it keeps to the sink of its kind.
func relayPaymentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := paymentsv1.NewPaymentQueryServiceClient(conn)
	found, err := reader.LookupPayment(ctx, &paymentsv1.LookupPaymentRequest{PaymentId: "default-relay-payment-id"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentQueryService/LookupPayment: %w", err)
	}
	record := relayPaymentIDRecord{
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Number:        found.GetPayment().GetNumber(),
		Notes:         found.GetPayment().GetNotes(),
	}
	sinks := map[string]relayPaymentIDWriter{
		"customer-approval":        relayPaymentIDCustomerApproval{client: customersv1.NewCustomerApprovalServiceClient(conn)},
		"risk-assessment-workflow": relayPaymentIDRiskAssessmentWorkflow{client: fraudv1.NewRiskAssessmentWorkflowServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("RELAY_PAYMENT_ID_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, record)
}

// relayPaymentIDWriter is where relayPaymentID hands each record.
type relayPaymentIDWriter interface {
	Write(ctx context.Context, rec relayPaymentIDRecord) error
}

// relayPaymentIDRecord is what relayPaymentID keeps of each LookupPayment response.
type relayPaymentIDRecord struct {
	CorrelationID string
	Number        string
	Notes         string
}

// relayPaymentIDCustomerApproval writes records to acme.customers.v1.CustomerApprovalService.
type relayPaymentIDCustomerApproval struct {
	client customersv1.CustomerApprovalServiceClient
}

func (s relayPaymentIDCustomerApproval) Write(ctx context.Context, rec relayPaymentIDRecord) error {
	_, err := s.client.SubmitCustomer(ctx, &customersv1.SubmitCustomerRequest{Reason: rec.Number, Details: &customersv1.SubmitCustomerRequest_Details{ApproverEmail: rec.Notes}, Customer: &customersv1.Customer{CustomerId: rec.CorrelationID}})
	return err
}

// relayPaymentIDRiskAssessmentWorkflow sends records to acme.fraud.v1.RiskAssessmentWorkflowService.
type relayPaymentIDRiskAssessmentWorkflow struct {
	client fraudv1.RiskAssessmentWorkflowServiceClient
}

func (s relayPaymentIDRiskAssessmentWorkflow) Write(ctx context.Context, rec relayPaymentIDRecord) error {
	_, err := s.client.ResumeRiskAssessmentWorkflow(ctx, &fraudv1.ResumeRiskAssessmentWorkflowRequest{RiskAssessment: &fraudv1.RiskAssessment{RiskAssessmentId: rec.Notes}, Reason: rec.Number})
	return err
}
