package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	datasetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datasets/v1"
	dispatchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/dispatch/v1"
	forecastingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forecasting/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"google.golang.org/grpc"
)

// mirrorDemandForecastStatus reads acme.forecasting.v1.DemandForecastQueryService/LookupDemandForecast and hands what it keeps to the sink of its kind.
func mirrorDemandForecastStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := forecastingv1.NewDemandForecastQueryServiceClient(conn)
	resp, err := origin.LookupDemandForecast(ctx, &forecastingv1.LookupDemandForecastRequest{DemandForecastId: "live-mirror-demand-forecast-status"})
	if err != nil {
		return fmt.Errorf("acme.forecasting.v1.DemandForecastQueryService/LookupDemandForecast: %w", err)
	}
	entry := mirrorDemandForecastStatusRecord{
		Status:           resp.GetResult().GetStatus(),
		DemandForecastID: resp.GetDemandForecast().GetDemandForecastId(),
		CorrelationID:    resp.GetResult().GetCorrelationId(),
		Number:           resp.GetDemandForecast().GetNumber(),
	}
	return actOnMirrorDemandForecastStatus(ctx, "dispatch-order-query", entry, conn)
}

// mirrorDemandForecastStatusDestination is where mirrorDemandForecastStatus hands each record.
type mirrorDemandForecastStatusDestination interface {
	Forward(ctx context.Context, rec mirrorDemandForecastStatusRecord) error
}

// mirrorDemandForecastStatusRecord is what mirrorDemandForecastStatus keeps of each LookupDemandForecast response.
type mirrorDemandForecastStatusRecord struct {
	Status           string
	DemandForecastID string
	CorrelationID    string
	Number           string
}

// mirrorDemandForecastStatusDatasetQuery passes records to acme.datasets.v1.DatasetQueryService.
type mirrorDemandForecastStatusDatasetQuery struct {
	client datasetsv1.DatasetQueryServiceClient
}

func (s mirrorDemandForecastStatusDatasetQuery) Forward(ctx context.Context, rec mirrorDemandForecastStatusRecord) error {
	_, err := s.client.CountDatasets(ctx, &datasetsv1.CountDatasetsRequest{Page: &commonv1.PageRequest{PageToken: rec.DemandForecastID}, Filter: &datasetsv1.CountDatasetsRequest_Filter{Query: rec.Number}, OrderBy: rec.CorrelationID})
	return err
}

// mirrorDemandForecastStatusCustomerSegmentApproval passes records to acme.customers.v1.CustomerSegmentApprovalService.
type mirrorDemandForecastStatusCustomerSegmentApproval struct {
	client customersv1.CustomerSegmentApprovalServiceClient
}

func (s mirrorDemandForecastStatusCustomerSegmentApproval) Forward(ctx context.Context, rec mirrorDemandForecastStatusRecord) error {
	_, err := s.client.GetCustomerSegmentApprovalStatus(ctx, &customersv1.GetCustomerSegmentApprovalStatusRequest{CustomerSegmentId: rec.DemandForecastID})
	return err
}

// mirrorDemandForecastStatusDispatchOrderQuery sends records to acme.dispatch.v1.DispatchOrderQueryService.
type mirrorDemandForecastStatusDispatchOrderQuery struct {
	client dispatchv1.DispatchOrderQueryServiceClient
}

func (s mirrorDemandForecastStatusDispatchOrderQuery) Forward(ctx context.Context, rec mirrorDemandForecastStatusRecord) error {
	_, err := s.client.CountDispatchOrders(ctx, &dispatchv1.CountDispatchOrdersRequest{Filter: &dispatchv1.CountDispatchOrdersRequest_Filter{Region: rec.CorrelationID, OwnerId: rec.DemandForecastID}, OrderBy: rec.Number})
	return err
}

// mirrorDemandForecastStatusRefundQuery writes records to acme.payments.v1.RefundQueryService.
type mirrorDemandForecastStatusRefundQuery struct {
	client paymentsv1.RefundQueryServiceClient
}

func (s mirrorDemandForecastStatusRefundQuery) Forward(ctx context.Context, rec mirrorDemandForecastStatusRecord) error {
	_, err := s.client.FindRefunds(ctx, &paymentsv1.FindRefundsRequest{OrderBy: rec.Status})
	return err
}

// actOnMirrorDemandForecastStatus runs the action registered for kind.
func actOnMirrorDemandForecastStatus(ctx context.Context, kind string, rec mirrorDemandForecastStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"dataset-query": func(ctx context.Context) error {
			return mirrorDemandForecastStatusDatasetQuery{client: datasetsv1.NewDatasetQueryServiceClient(conn)}.Forward(ctx, rec)
		},
		"customer-segment-approval": func(ctx context.Context) error {
			return mirrorDemandForecastStatusCustomerSegmentApproval{client: customersv1.NewCustomerSegmentApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"dispatch-order-query": func(ctx context.Context) error {
			return mirrorDemandForecastStatusDispatchOrderQuery{client: dispatchv1.NewDispatchOrderQueryServiceClient(conn)}.Forward(ctx, rec)
		},
		"refund-query": func(ctx context.Context) error {
			return mirrorDemandForecastStatusRefundQuery{client: paymentsv1.NewRefundQueryServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
