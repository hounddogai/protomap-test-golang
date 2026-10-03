package main

import (
	"context"
	"fmt"

	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"google.golang.org/grpc"
)

// forwardPartnerIntegrationWorkflowStatus reads acme.partnerapi.v1.PartnerIntegrationWorkflowService/RetryPartnerIntegrationWorkflow and hands what it keeps to the sink of its kind.
func forwardPartnerIntegrationWorkflowStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := partnerapiv1.NewPartnerIntegrationWorkflowServiceClient(conn)
	reply, err := upstream.RetryPartnerIntegrationWorkflow(ctx, &partnerapiv1.RetryPartnerIntegrationWorkflowRequest{PartnerIntegrationId: "nightly-forward-partner-integration-workflow-status"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerIntegrationWorkflowService/RetryPartnerIntegrationWorkflow: %w", err)
	}
	record := forwardPartnerIntegrationWorkflowStatusRecord{
		Status:       reply.GetOutcome().GetStatus(),
		ReferenceID:  reply.GetOutcome().GetReferenceId(),
		Message:      reply.GetOutcome().GetMessage(),
		ResultStatus: reply.GetResult().GetStatus(),
	}
	sinks := map[string]forwardPartnerIntegrationWorkflowStatusSink{
		"compliance-case-calculation":  forwardPartnerIntegrationWorkflowStatusComplianceCaseCalculation{client: compliancev1.NewComplianceCaseCalculationServiceClient(conn)},
		"software-license-calculation": forwardPartnerIntegrationWorkflowStatusSoftwareLicenseCalculation{client: licensingv1.NewSoftwareLicenseCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "compliance-case-calculation" {
			continue
		}
		if err := sink.Deliver(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// forwardPartnerIntegrationWorkflowStatusSink is where forwardPartnerIntegrationWorkflowStatus hands each record.
type forwardPartnerIntegrationWorkflowStatusSink interface {
	Deliver(ctx context.Context, rec forwardPartnerIntegrationWorkflowStatusRecord) error
}

// forwardPartnerIntegrationWorkflowStatusRecord is what forwardPartnerIntegrationWorkflowStatus keeps of each RetryPartnerIntegrationWorkflow response.
type forwardPartnerIntegrationWorkflowStatusRecord struct {
	Status       string
	ReferenceID  string
	Message      string
	ResultStatus string
}

// forwardPartnerIntegrationWorkflowStatusComplianceCaseCalculation sends records to acme.compliance.v1.ComplianceCaseCalculationService.
type forwardPartnerIntegrationWorkflowStatusComplianceCaseCalculation struct {
	client compliancev1.ComplianceCaseCalculationServiceClient
}

func (s forwardPartnerIntegrationWorkflowStatusComplianceCaseCalculation) Deliver(ctx context.Context, rec forwardPartnerIntegrationWorkflowStatusRecord) error {
	_, err := s.client.EstimateComplianceCase(ctx, &compliancev1.EstimateComplianceCaseRequest{Details: &compliancev1.EstimateComplianceCaseRequest_Details{CurrencyCode: rec.Status}, ComplianceCase: &compliancev1.ComplianceCase{ComplianceCaseId: rec.ResultStatus}})
	return err
}

// forwardPartnerIntegrationWorkflowStatusSoftwareLicenseCalculation sends records to acme.licensing.v1.SoftwareLicenseCalculationService.
type forwardPartnerIntegrationWorkflowStatusSoftwareLicenseCalculation struct {
	client licensingv1.SoftwareLicenseCalculationServiceClient
}

func (s forwardPartnerIntegrationWorkflowStatusSoftwareLicenseCalculation) Deliver(ctx context.Context, rec forwardPartnerIntegrationWorkflowStatusRecord) error {
	_, err := s.client.RecalculateSoftwareLicenses(ctx, &licensingv1.RecalculateSoftwareLicensesRequest{Reason: rec.Message})
	return err
}
