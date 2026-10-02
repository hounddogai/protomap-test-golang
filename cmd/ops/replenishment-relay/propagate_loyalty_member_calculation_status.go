package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateLoyaltyMemberCalculationStatus reads acme.loyalty.v1.LoyaltyMemberCalculationService/ExplainLoyaltyMemberCalculation and hands what it keeps to the sink of its kind.
func propagateLoyaltyMemberCalculationStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := loyaltyv1.NewLoyaltyMemberCalculationServiceClient(conn)
	reply, err := source.ExplainLoyaltyMemberCalculation(ctx, &loyaltyv1.ExplainLoyaltyMemberCalculationRequest{LoyaltyMemberId: "default-propagate-loyalty-member-calculation-status"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.LoyaltyMemberCalculationService/ExplainLoyaltyMemberCalculation: %w", err)
	}
	row := propagateLoyaltyMemberCalculationStatusRecord{
		Status:       reply.GetOutcome().GetStatus(),
		ResultStatus: text.Normalize(reply.GetResult().GetStatus()),
	}
	sinks := []propagateLoyaltyMemberCalculationStatusWriter{
		propagateLoyaltyMemberCalculationStatusReturnLabelValidation{client: returnsv1.NewReturnLabelValidationServiceClient(conn)},
		propagateLoyaltyMemberCalculationStatusSearchIndexValidation{client: searchv1.NewSearchIndexValidationServiceClient(conn)},
		propagateLoyaltyMemberCalculationStatusFraudRuleApproval{client: fraudv1.NewFraudRuleApprovalServiceClient(conn)},
		propagateLoyaltyMemberCalculationStatusMetricSeriesValidation{client: metricsv1.NewMetricSeriesValidationServiceClient(conn)},
	}
	return sinks[3].Write(ctx, row)
}

// propagateLoyaltyMemberCalculationStatusWriter is where propagateLoyaltyMemberCalculationStatus hands each record.
type propagateLoyaltyMemberCalculationStatusWriter interface {
	Write(ctx context.Context, rec propagateLoyaltyMemberCalculationStatusRecord) error
}

// propagateLoyaltyMemberCalculationStatusRecord is what propagateLoyaltyMemberCalculationStatus keeps of each ExplainLoyaltyMemberCalculation response.
type propagateLoyaltyMemberCalculationStatusRecord struct {
	Status       string
	ResultStatus string
}

// propagateLoyaltyMemberCalculationStatusReturnLabelValidation passes records to acme.returns.v1.ReturnLabelValidationService.
type propagateLoyaltyMemberCalculationStatusReturnLabelValidation struct {
	client returnsv1.ReturnLabelValidationServiceClient
}

func (s propagateLoyaltyMemberCalculationStatusReturnLabelValidation) Write(ctx context.Context, rec propagateLoyaltyMemberCalculationStatusRecord) error {
	_, err := s.client.PreviewReturnLabel(ctx, &returnsv1.PreviewReturnLabelRequest{ReturnLabelId: rec.Status, Reason: rec.ResultStatus})
	return err
}

// propagateLoyaltyMemberCalculationStatusSearchIndexValidation hands records to acme.search.v1.SearchIndexValidationService.
type propagateLoyaltyMemberCalculationStatusSearchIndexValidation struct {
	client searchv1.SearchIndexValidationServiceClient
}

func (s propagateLoyaltyMemberCalculationStatusSearchIndexValidation) Write(ctx context.Context, rec propagateLoyaltyMemberCalculationStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ScoreSearchIndex, &searchv1.ScoreSearchIndexRequest{SearchIndex: &searchv1.SearchIndex{SearchIndexId: rec.Status}})
	return err
}

// propagateLoyaltyMemberCalculationStatusFraudRuleApproval hands records to acme.fraud.v1.FraudRuleApprovalService.
type propagateLoyaltyMemberCalculationStatusFraudRuleApproval struct {
	client fraudv1.FraudRuleApprovalServiceClient
}

func (s propagateLoyaltyMemberCalculationStatusFraudRuleApproval) Write(ctx context.Context, rec propagateLoyaltyMemberCalculationStatusRecord) error {
	_, err := s.client.ListPendingFraudRules(ctx, &fraudv1.ListPendingFraudRulesRequest{Filter: &fraudv1.ListPendingFraudRulesRequest_Filter{Region: rec.ResultStatus}})
	return err
}

// propagateLoyaltyMemberCalculationStatusMetricSeriesValidation sends records to acme.metrics.v1.MetricSeriesValidationService.
type propagateLoyaltyMemberCalculationStatusMetricSeriesValidation struct {
	client metricsv1.MetricSeriesValidationServiceClient
}

func (s propagateLoyaltyMemberCalculationStatusMetricSeriesValidation) Write(ctx context.Context, rec propagateLoyaltyMemberCalculationStatusRecord) error {
	_, err := s.client.LintMetricSerieses(ctx, &metricsv1.LintMetricSeriesesRequest{Details: &metricsv1.LintMetricSeriesesRequest_Details{Locale: rec.ResultStatus}, MetricSeries: &metricsv1.MetricSeries{Code: rec.Status}})
	return err
}
