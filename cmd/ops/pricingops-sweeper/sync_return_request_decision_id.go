package main

import (
	"context"
	"fmt"
	"log/slog"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncReturnRequestDecisionID reads acme.returns.v1.ReturnRequestValidationService/ExplainReturnRequestDecision and hands what it keeps to the sink of its kind.
func syncReturnRequestDecisionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := returnsv1.NewReturnRequestValidationServiceClient(conn)
	got, err := source.ExplainReturnRequestDecision(ctx, &returnsv1.ExplainReturnRequestDecisionRequest{ReturnRequestId: "primary-sync-return-request-decision-id"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.ReturnRequestValidationService/ExplainReturnRequestDecision: %w", err)
	}
	rec := syncReturnRequestDecisionIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Number:        text.Normalize(got.GetReturnRequest().GetNumber()),
		Message:       got.GetOutcome().GetMessage(),
		Status:        text.Normalize(got.GetOutcome().GetStatus()),
	}
	return dispatchSyncReturnRequestDecisionID(ctx, "replenishment-plan-approval", rec, conn)
}

// syncReturnRequestDecisionIDTarget is where syncReturnRequestDecisionID hands each record.
type syncReturnRequestDecisionIDTarget interface {
	Deliver(ctx context.Context, rec syncReturnRequestDecisionIDRecord) error
}

// syncReturnRequestDecisionIDRecord is what syncReturnRequestDecisionID keeps of each ExplainReturnRequestDecision response.
type syncReturnRequestDecisionIDRecord struct {
	CorrelationID string
	Number        string
	Message       string
	Status        string
}

// syncReturnRequestDecisionIDPolicyQuery passes records to acme.insurance.v1.PolicyQueryService.
type syncReturnRequestDecisionIDPolicyQuery struct {
	client insurancev1.PolicyQueryServiceClient
}

func (s syncReturnRequestDecisionIDPolicyQuery) Deliver(ctx context.Context, rec syncReturnRequestDecisionIDRecord) error {
	_, err := s.client.PeekPolicy(ctx, &insurancev1.PeekPolicyRequest{PolicyId: rec.Status})
	return err
}

// syncReturnRequestDecisionIDReplenishmentPlanApproval writes records to acme.inventory.v1.ReplenishmentPlanApprovalService.
type syncReturnRequestDecisionIDReplenishmentPlanApproval struct {
	client inventoryv1.ReplenishmentPlanApprovalServiceClient
}

func (s syncReturnRequestDecisionIDReplenishmentPlanApproval) Deliver(ctx context.Context, rec syncReturnRequestDecisionIDRecord) error {
	_, err := s.client.EscalateReplenishmentPlan(ctx, &inventoryv1.EscalateReplenishmentPlanRequest{ReplenishmentPlan: &inventoryv1.ReplenishmentPlan{ReplenishmentPlanId: rec.Message, Notes: rec.CorrelationID}})
	return err
}

// syncReturnRequestDecisionIDRiskAssessmentQuery writes records to acme.fraud.v1.RiskAssessmentQueryService.
type syncReturnRequestDecisionIDRiskAssessmentQuery struct {
	client fraudv1.RiskAssessmentQueryServiceClient
}

func (s syncReturnRequestDecisionIDRiskAssessmentQuery) Deliver(ctx context.Context, rec syncReturnRequestDecisionIDRecord) error {
	_, err := s.client.BrowseRiskAssessments(ctx, &fraudv1.BrowseRiskAssessmentsRequest{Filter: &fraudv1.BrowseRiskAssessmentsRequest_Filter{OwnerId: rec.Number}})
	return err
}

// syncReturnRequestDecisionIDLogOnly only logs, for kinds no service takes yet.
type syncReturnRequestDecisionIDLogOnly struct{}

func (syncReturnRequestDecisionIDLogOnly) Deliver(ctx context.Context, rec syncReturnRequestDecisionIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchSyncReturnRequestDecisionID picks the writer of a kind and runs it.
func dispatchSyncReturnRequestDecisionID(ctx context.Context, kind string, rec syncReturnRequestDecisionIDRecord, conn grpc.ClientConnInterface) error {
	write := syncReturnRequestDecisionIDLogOnly{}.Deliver
	switch kind {
	case "policy-query":
		write = syncReturnRequestDecisionIDPolicyQuery{client: insurancev1.NewPolicyQueryServiceClient(conn)}.Deliver
	case "replenishment-plan-approval":
		write = syncReturnRequestDecisionIDReplenishmentPlanApproval{client: inventoryv1.NewReplenishmentPlanApprovalServiceClient(conn)}.Deliver
	case "risk-assessment-query":
		write = syncReturnRequestDecisionIDRiskAssessmentQuery{client: fraudv1.NewRiskAssessmentQueryServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
