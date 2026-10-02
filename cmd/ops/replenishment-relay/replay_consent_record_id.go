package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayConsentRecordID reads acme.customers.v1.ConsentRecordApprovalService/EscalateConsentRecord and hands what it keeps to the sink of its kind.
func replayConsentRecordID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := customersv1.NewConsentRecordApprovalServiceClient(conn)
	got, err := reader.EscalateConsentRecord(ctx, &customersv1.EscalateConsentRecordRequest{ConsentRecordId: "primary-replay-consent-record-id"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.ConsentRecordApprovalService/EscalateConsentRecord: %w", err)
	}
	record := replayConsentRecordIDRecord{
		CorrelationID:   got.GetResult().GetCorrelationId(),
		Message:         text.Normalize(got.GetOutcome().GetMessage()),
		ConsentRecordID: got.GetConsentRecord().GetConsentRecordId(),
		Status:          got.GetResult().GetStatus(),
	}
	return actOnReplayConsentRecordID(ctx, "product-review-workflow", record, conn)
}

// replayConsentRecordIDTarget is where replayConsentRecordID hands each record.
type replayConsentRecordIDTarget interface {
	Deliver(ctx context.Context, rec replayConsentRecordIDRecord) error
}

// replayConsentRecordIDRecord is what replayConsentRecordID keeps of each EscalateConsentRecord response.
type replayConsentRecordIDRecord struct {
	CorrelationID   string
	Message         string
	ConsentRecordID string
	Status          string
}

// replayConsentRecordIDProductReviewWorkflow writes records to acme.reviews.v1.ProductReviewWorkflowService.
type replayConsentRecordIDProductReviewWorkflow struct {
	client reviewsv1.ProductReviewWorkflowServiceClient
}

func (s replayConsentRecordIDProductReviewWorkflow) Deliver(ctx context.Context, rec replayConsentRecordIDRecord) error {
	_, err := s.client.RetryProductReviewWorkflow(ctx, &reviewsv1.RetryProductReviewWorkflowRequest{Reason: rec.Status, Details: &reviewsv1.RetryProductReviewWorkflowRequest_Details{Step: rec.ConsentRecordID}})
	return err
}

// replayConsentRecordIDRiskAssessmentApproval sends records to acme.fraud.v1.RiskAssessmentApprovalService.
type replayConsentRecordIDRiskAssessmentApproval struct {
	client fraudv1.RiskAssessmentApprovalServiceClient
}

func (s replayConsentRecordIDRiskAssessmentApproval) Deliver(ctx context.Context, rec replayConsentRecordIDRecord) error {
	_, err := s.client.SubmitRiskAssessment(ctx, &fraudv1.SubmitRiskAssessmentRequest{Details: &fraudv1.SubmitRiskAssessmentRequest_Details{ApproverEmail: rec.ConsentRecordID}})
	return err
}

// replayConsentRecordIDReplenishmentPlanApproval passes records to acme.inventory.v1.ReplenishmentPlanApprovalService.
type replayConsentRecordIDReplenishmentPlanApproval struct {
	client inventoryv1.ReplenishmentPlanApprovalServiceClient
}

func (s replayConsentRecordIDReplenishmentPlanApproval) Deliver(ctx context.Context, rec replayConsentRecordIDRecord) error {
	_, err := s.client.SubmitReplenishmentPlan(ctx, &inventoryv1.SubmitReplenishmentPlanRequest{Details: &inventoryv1.SubmitReplenishmentPlanRequest_Details{ApproverEmail: rec.Status}})
	return err
}

// actOnReplayConsentRecordID runs the action registered for kind.
func actOnReplayConsentRecordID(ctx context.Context, kind string, rec replayConsentRecordIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"product-review-workflow": func(ctx context.Context) error {
			return replayConsentRecordIDProductReviewWorkflow{client: reviewsv1.NewProductReviewWorkflowServiceClient(conn)}.Deliver(ctx, rec)
		},
		"risk-assessment-approval": func(ctx context.Context) error {
			return replayConsentRecordIDRiskAssessmentApproval{client: fraudv1.NewRiskAssessmentApprovalServiceClient(conn)}.Deliver(ctx, rec)
		},
		"replenishment-plan-approval": func(ctx context.Context) error {
			return replayConsentRecordIDReplenishmentPlanApproval{client: inventoryv1.NewReplenishmentPlanApprovalServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
