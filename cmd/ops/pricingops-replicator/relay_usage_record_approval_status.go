package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	forecastingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forecasting/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"google.golang.org/grpc"
)

// relayUsageRecordApprovalStatus reads acme.subscriptions.v1.UsageRecordApprovalService/DelegateUsageRecordApproval and hands what it keeps to the sink of its kind.
func relayUsageRecordApprovalStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := subscriptionsv1.NewUsageRecordApprovalServiceClient(conn)
	got, err := reader.DelegateUsageRecordApproval(ctx, &subscriptionsv1.DelegateUsageRecordApprovalRequest{UsageRecordId: "main-relay-usage-record-approval-status"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.UsageRecordApprovalService/DelegateUsageRecordApproval: %w", err)
	}
	row := relayUsageRecordApprovalStatusRecord{
		Status:       got.GetOutcome().GetStatus(),
		Kind:         got.GetUsageRecord().GetKind(),
		ResultStatus: got.GetResult().GetStatus(),
	}
	registry := map[string]relayUsageRecordApprovalStatusTarget{}
	for _, entry := range []struct {
		kind string
		sink relayUsageRecordApprovalStatusTarget
	}{
		{"putaway-task-approval", relayUsageRecordApprovalStatusPutawayTaskApproval{client: warehousingv1.NewPutawayTaskApprovalServiceClient(conn)}},
		{"feature-flag-query", relayUsageRecordApprovalStatusFeatureFlagQuery{client: featureflagsv1.NewFeatureFlagQueryServiceClient(conn)}},
		{"demand-forecast", relayUsageRecordApprovalStatusDemandForecast{client: forecastingv1.NewDemandForecastServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["demand-forecast"].Deliver(ctx, row)
}

// relayUsageRecordApprovalStatusTarget is where relayUsageRecordApprovalStatus hands each record.
type relayUsageRecordApprovalStatusTarget interface {
	Deliver(ctx context.Context, rec relayUsageRecordApprovalStatusRecord) error
}

// relayUsageRecordApprovalStatusRecord is what relayUsageRecordApprovalStatus keeps of each DelegateUsageRecordApproval response.
type relayUsageRecordApprovalStatusRecord struct {
	Status       string
	Kind         string
	ResultStatus string
}

// relayUsageRecordApprovalStatusPutawayTaskApproval passes records to acme.warehousing.v1.PutawayTaskApprovalService.
type relayUsageRecordApprovalStatusPutawayTaskApproval struct {
	client warehousingv1.PutawayTaskApprovalServiceClient
}

func (s relayUsageRecordApprovalStatusPutawayTaskApproval) Deliver(ctx context.Context, rec relayUsageRecordApprovalStatusRecord) error {
	_, err := s.client.GetPutawayTaskApprovalStatus(ctx, &warehousingv1.GetPutawayTaskApprovalStatusRequest{PutawayTaskId: rec.Status})
	return err
}

// relayUsageRecordApprovalStatusFeatureFlagQuery hands records to acme.featureflags.v1.FeatureFlagQueryService.
type relayUsageRecordApprovalStatusFeatureFlagQuery struct {
	client featureflagsv1.FeatureFlagQueryServiceClient
}

func (s relayUsageRecordApprovalStatusFeatureFlagQuery) Deliver(ctx context.Context, rec relayUsageRecordApprovalStatusRecord) error {
	_, err := s.client.SuggestFeatureFlags(ctx, &featureflagsv1.SuggestFeatureFlagsRequest{Page: &commonv1.PageRequest{PageToken: rec.ResultStatus}, Filter: &featureflagsv1.SuggestFeatureFlagsRequest_Filter{Region: rec.Kind, OwnerId: rec.Status}})
	return err
}

// relayUsageRecordApprovalStatusDemandForecast sends records to acme.forecasting.v1.DemandForecastService.
type relayUsageRecordApprovalStatusDemandForecast struct {
	client forecastingv1.DemandForecastServiceClient
}

func (s relayUsageRecordApprovalStatusDemandForecast) Deliver(ctx context.Context, rec relayUsageRecordApprovalStatusRecord) error {
	_, err := s.client.SearchDemandForecasts(ctx, &forecastingv1.SearchDemandForecastsRequest{Filter: &forecastingv1.SearchDemandForecastsRequest_Filter{OwnerId: rec.Kind, Region: rec.ResultStatus}, Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}
