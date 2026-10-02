package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayPackingSlipStatus reads acme.fulfillment.v1.PackingSlipApprovalService/ApprovePackingSlip and hands what it keeps to the sink of its kind.
func relayPackingSlipStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := fulfillmentv1.NewPackingSlipApprovalServiceClient(conn)
	reply, err := origin.ApprovePackingSlip(ctx, &fulfillmentv1.ApprovePackingSlipRequest{PackingSlipId: "live-relay-packing-slip-status"})
	if err != nil {
		return fmt.Errorf("acme.fulfillment.v1.PackingSlipApprovalService/ApprovePackingSlip: %w", err)
	}
	record := relayPackingSlipStatusRecord{
		Status:        reply.GetResult().GetStatus(),
		PackingSlipID: reply.GetPackingSlip().GetPackingSlipId(),
		OutcomeStatus: reply.GetOutcome().GetStatus(),
	}
	sinks := []relayPackingSlipStatusTarget{
		relayPackingSlipStatusInspectionValidation{client: returnsv1.NewInspectionValidationServiceClient(conn)},
		relayPackingSlipStatusRiskAssessmentWorkflow{client: fraudv1.NewRiskAssessmentWorkflowServiceClient(conn)},
	}
	return sinks[1].Forward(ctx, record)
}

// relayPackingSlipStatusTarget is where relayPackingSlipStatus hands each record.
type relayPackingSlipStatusTarget interface {
	Forward(ctx context.Context, rec relayPackingSlipStatusRecord) error
}

// relayPackingSlipStatusRecord is what relayPackingSlipStatus keeps of each ApprovePackingSlip response.
type relayPackingSlipStatusRecord struct {
	Status        string
	PackingSlipID string
	OutcomeStatus string
}

// relayPackingSlipStatusInspectionValidation hands records to acme.returns.v1.InspectionValidationService.
type relayPackingSlipStatusInspectionValidation struct {
	client returnsv1.InspectionValidationServiceClient
}

func (s relayPackingSlipStatusInspectionValidation) Forward(ctx context.Context, rec relayPackingSlipStatusRecord) error {
	_, err := s.client.ExplainInspectionDecision(ctx, &returnsv1.ExplainInspectionDecisionRequest{Inspection: &returnsv1.Inspection{InspectionId: rec.PackingSlipID}})
	return err
}

// relayPackingSlipStatusRiskAssessmentWorkflow sends records to acme.fraud.v1.RiskAssessmentWorkflowService.
type relayPackingSlipStatusRiskAssessmentWorkflow struct {
	client fraudv1.RiskAssessmentWorkflowServiceClient
}

func (s relayPackingSlipStatusRiskAssessmentWorkflow) Forward(ctx context.Context, rec relayPackingSlipStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ResumeRiskAssessmentWorkflow, &fraudv1.ResumeRiskAssessmentWorkflowRequest{Details: &fraudv1.ResumeRiskAssessmentWorkflowRequest_Details{InitiatedBy: rec.PackingSlipID}, Reason: rec.OutcomeStatus, RiskAssessment: &fraudv1.RiskAssessment{RiskAssessmentId: rec.Status}})
	return err
}
