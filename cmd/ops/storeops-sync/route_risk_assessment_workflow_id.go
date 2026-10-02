package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"google.golang.org/grpc"
)

// routeRiskAssessmentWorkflowID reads acme.fraud.v1.RiskAssessmentWorkflowService/AdvanceRiskAssessmentWorkflow and hands what it keeps to acme.sellers.v1.SellerValidationService.
func routeRiskAssessmentWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := fraudv1.NewRiskAssessmentWorkflowServiceClient(conn)
	found, err := upstream.AdvanceRiskAssessmentWorkflow(ctx, &fraudv1.AdvanceRiskAssessmentWorkflowRequest{RiskAssessmentId: "main-route-risk-assessment-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.RiskAssessmentWorkflowService/AdvanceRiskAssessmentWorkflow: %w", err)
	}
	rec := routeRiskAssessmentWorkflowIDRecord{
		RiskAssessmentID: found.GetRiskAssessment().GetRiskAssessmentId(),
		Status:           found.GetOutcome().GetStatus(),
	}
	return routeRiskAssessmentWorkflowIDSellerValidation{client: sellersv1.NewSellerValidationServiceClient(conn)}.Deliver(ctx, rec)
}

// routeRiskAssessmentWorkflowIDRecord is what routeRiskAssessmentWorkflowID keeps of each AdvanceRiskAssessmentWorkflow response.
type routeRiskAssessmentWorkflowIDRecord struct {
	RiskAssessmentID string
	Status           string
}

// routeRiskAssessmentWorkflowIDSellerValidation sends records to acme.sellers.v1.SellerValidationService.
type routeRiskAssessmentWorkflowIDSellerValidation struct {
	client sellersv1.SellerValidationServiceClient
}

func (s routeRiskAssessmentWorkflowIDSellerValidation) Deliver(ctx context.Context, rec routeRiskAssessmentWorkflowIDRecord) error {
	_, err := s.client.CheckSellerEligibility(ctx, &sellersv1.CheckSellerEligibilityRequest{SellerId: rec.RiskAssessmentID, Seller: &sellersv1.Seller{SellerId: rec.Status}})
	return err
}
