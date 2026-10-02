package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayRiskAssessmentWorkflowStatus reads acme.fraud.v1.RiskAssessmentWorkflowService/SignalRiskAssessmentWorkflow and hands what it keeps to the sink of its kind.
func relayRiskAssessmentWorkflowStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := fraudv1.NewRiskAssessmentWorkflowServiceClient(conn)
	reply, err := upstream.SignalRiskAssessmentWorkflow(ctx, &fraudv1.SignalRiskAssessmentWorkflowRequest{Reason: "current-relay-risk-assessment-workflow-status"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.RiskAssessmentWorkflowService/SignalRiskAssessmentWorkflow: %w", err)
	}
	row := relayRiskAssessmentWorkflowStatusRecord{
		Status:  text.Normalize(reply.GetResult().GetStatus()),
		Subject: reply.GetRiskAssessment().GetSubject(),
		Message: reply.GetOutcome().GetMessage(),
	}
	return deliverRelayRiskAssessmentWorkflowStatus(ctx, "preference-calculation", row, conn)
}

// relayRiskAssessmentWorkflowStatusTarget is where relayRiskAssessmentWorkflowStatus hands each record.
type relayRiskAssessmentWorkflowStatusTarget interface {
	Apply(ctx context.Context, rec relayRiskAssessmentWorkflowStatusRecord) error
}

// relayRiskAssessmentWorkflowStatusRecord is what relayRiskAssessmentWorkflowStatus keeps of each SignalRiskAssessmentWorkflow response.
type relayRiskAssessmentWorkflowStatusRecord struct {
	Status  string
	Subject string
	Message string
}

// relayRiskAssessmentWorkflowStatusProductReviewApproval passes records to acme.reviews.v1.ProductReviewApprovalService.
type relayRiskAssessmentWorkflowStatusProductReviewApproval struct {
	client reviewsv1.ProductReviewApprovalServiceClient
}

func (s relayRiskAssessmentWorkflowStatusProductReviewApproval) Apply(ctx context.Context, rec relayRiskAssessmentWorkflowStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetProductReviewApprovalStatus, &reviewsv1.GetProductReviewApprovalStatusRequest{ProductReviewId: rec.Message})
	return err
}

// relayRiskAssessmentWorkflowStatusReturnRequestQuery hands records to acme.returns.v1.ReturnRequestQueryService.
type relayRiskAssessmentWorkflowStatusReturnRequestQuery struct {
	client returnsv1.ReturnRequestQueryServiceClient
}

func (s relayRiskAssessmentWorkflowStatusReturnRequestQuery) Apply(ctx context.Context, rec relayRiskAssessmentWorkflowStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekReturnRequest, &returnsv1.PeekReturnRequestRequest{ReturnRequestId: rec.Message})
	return err
}

// relayRiskAssessmentWorkflowStatusPreferenceCalculation writes records to acme.customers.v1.PreferenceCalculationService.
type relayRiskAssessmentWorkflowStatusPreferenceCalculation struct {
	client customersv1.PreferenceCalculationServiceClient
}

func (s relayRiskAssessmentWorkflowStatusPreferenceCalculation) Apply(ctx context.Context, rec relayRiskAssessmentWorkflowStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculatePreference, &customersv1.CalculatePreferenceRequest{Preference: &customersv1.Preference{PreferenceId: rec.Message, Description: rec.Status}, Details: &customersv1.CalculatePreferenceRequest_Details{CurrencyCode: rec.Subject}})
	return err
}

// relayRiskAssessmentWorkflowStatusLogOnly only logs, for kinds no service takes yet.
type relayRiskAssessmentWorkflowStatusLogOnly struct{}

func (relayRiskAssessmentWorkflowStatusLogOnly) Apply(ctx context.Context, rec relayRiskAssessmentWorkflowStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverRelayRiskAssessmentWorkflowStatus hands a record to the sink of its kind.
func deliverRelayRiskAssessmentWorkflowStatus(ctx context.Context, kind string, rec relayRiskAssessmentWorkflowStatusRecord, conn grpc.ClientConnInterface) error {
	var sink relayRiskAssessmentWorkflowStatusTarget = relayRiskAssessmentWorkflowStatusLogOnly{}
	switch kind {
	case "product-review-approval":
		sink = relayRiskAssessmentWorkflowStatusProductReviewApproval{client: reviewsv1.NewProductReviewApprovalServiceClient(conn)}
	case "return-request-query":
		sink = relayRiskAssessmentWorkflowStatusReturnRequestQuery{client: returnsv1.NewReturnRequestQueryServiceClient(conn)}
	case "preference-calculation":
		sink = relayRiskAssessmentWorkflowStatusPreferenceCalculation{client: customersv1.NewPreferenceCalculationServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
