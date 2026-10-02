package main

import (
	"context"
	"fmt"

	metricsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/metrics/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	timekeepingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/timekeeping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateMetricSeriesCode reads acme.metrics.v1.MetricSeriesValidationService/ScoreMetricSeries and hands what it keeps to the sink of its kind.
func propagateMetricSeriesCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := metricsv1.NewMetricSeriesValidationServiceClient(conn)
	found, err := source.ScoreMetricSeries(ctx, &metricsv1.ScoreMetricSeriesRequest{Reason: "main-propagate-metric-series-code"})
	if err != nil {
		return fmt.Errorf("acme.metrics.v1.MetricSeriesValidationService/ScoreMetricSeries: %w", err)
	}
	row := propagateMetricSeriesCodeRecord{
		Code:         text.Normalize(found.GetMetricSeries().GetCode()),
		CurrencyCode: found.GetBreakdown().GetCurrencyCode(),
	}
	return actOnPropagateMetricSeriesCode(ctx, "promotion-workflow", row, conn)
}

// propagateMetricSeriesCodeTarget is where propagateMetricSeriesCode hands each record.
type propagateMetricSeriesCodeTarget interface {
	Forward(ctx context.Context, rec propagateMetricSeriesCodeRecord) error
}

// propagateMetricSeriesCodeRecord is what propagateMetricSeriesCode keeps of each ScoreMetricSeries response.
type propagateMetricSeriesCodeRecord struct {
	Code         string
	CurrencyCode string
}

// propagateMetricSeriesCodeCampaignWorkflow passes records to acme.promotions.v1.CampaignWorkflowService.
type propagateMetricSeriesCodeCampaignWorkflow struct {
	client promotionsv1.CampaignWorkflowServiceClient
}

func (s propagateMetricSeriesCodeCampaignWorkflow) Forward(ctx context.Context, rec propagateMetricSeriesCodeRecord) error {
	_, err := s.client.SignalCampaignWorkflow(ctx, &promotionsv1.SignalCampaignWorkflowRequest{Campaign: &promotionsv1.Campaign{CampaignId: rec.CurrencyCode}})
	return err
}

// propagateMetricSeriesCodePromotionWorkflow hands records to acme.promotions.v1.PromotionWorkflowService.
type propagateMetricSeriesCodePromotionWorkflow struct {
	client promotionsv1.PromotionWorkflowServiceClient
}

func (s propagateMetricSeriesCodePromotionWorkflow) Forward(ctx context.Context, rec propagateMetricSeriesCodeRecord) error {
	_, err := s.client.RetryPromotionWorkflow(ctx, &promotionsv1.RetryPromotionWorkflowRequest{Reason: rec.CurrencyCode, Promotion: &promotionsv1.Promotion{PromotionId: rec.Code}})
	return err
}

// propagateMetricSeriesCodeTimesheetQuery passes records to acme.timekeeping.v1.TimesheetQueryService.
type propagateMetricSeriesCodeTimesheetQuery struct {
	client timekeepingv1.TimesheetQueryServiceClient
}

func (s propagateMetricSeriesCodeTimesheetQuery) Forward(ctx context.Context, rec propagateMetricSeriesCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupTimesheet, &timekeepingv1.LookupTimesheetRequest{TimesheetId: rec.Code})
	return err
}

// actOnPropagateMetricSeriesCode runs the action registered for kind.
func actOnPropagateMetricSeriesCode(ctx context.Context, kind string, rec propagateMetricSeriesCodeRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"campaign-workflow": func(ctx context.Context) error {
			return propagateMetricSeriesCodeCampaignWorkflow{client: promotionsv1.NewCampaignWorkflowServiceClient(conn)}.Forward(ctx, rec)
		},
		"promotion-workflow": func(ctx context.Context) error {
			return propagateMetricSeriesCodePromotionWorkflow{client: promotionsv1.NewPromotionWorkflowServiceClient(conn)}.Forward(ctx, rec)
		},
		"timesheet-query": func(ctx context.Context) error {
			return propagateMetricSeriesCodeTimesheetQuery{client: timekeepingv1.NewTimesheetQueryServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
