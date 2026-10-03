package main

import (
	"context"
	"fmt"
	"log/slog"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	routingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/routing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleRouteID reads acme.routing.v1.RouteCalculationService/QuoteRoute and hands what it keeps to the sink of its kind.
func settleRouteID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := routingv1.NewRouteCalculationServiceClient(conn)
	resp, err := upstream.QuoteRoute(ctx, &routingv1.QuoteRouteRequest{Reason: "nightly-settle-route-id"})
	if err != nil {
		return fmt.Errorf("acme.routing.v1.RouteCalculationService/QuoteRoute: %w", err)
	}
	entry := settleRouteIDRecord{
		RouteID:       resp.GetRoute().GetRouteId(),
		Status:        resp.GetResult().GetStatus(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return deliverSettleRouteID(ctx, "refund-query", entry, conn)
}

// settleRouteIDTarget is where settleRouteID hands each record.
type settleRouteIDTarget interface {
	Deliver(ctx context.Context, rec settleRouteIDRecord) error
}

// settleRouteIDRecord is what settleRouteID keeps of each QuoteRoute response.
type settleRouteIDRecord struct {
	RouteID       string
	Status        string
	CorrelationID string
}

// settleRouteIDRefundQuery writes records to acme.payments.v1.RefundQueryService.
type settleRouteIDRefundQuery struct {
	client paymentsv1.RefundQueryServiceClient
}

func (s settleRouteIDRefundQuery) Deliver(ctx context.Context, rec settleRouteIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizeRefunds, &paymentsv1.SummarizeRefundsRequest{Details: &paymentsv1.SummarizeRefundsRequest_Details{Format: rec.RouteID}})
	return err
}

// settleRouteIDOrderAmendmentLifecycle hands records to acme.orders.v1.OrderAmendmentLifecycleService.
type settleRouteIDOrderAmendmentLifecycle struct {
	client ordersv1.OrderAmendmentLifecycleServiceClient
}

func (s settleRouteIDOrderAmendmentLifecycle) Deliver(ctx context.Context, rec settleRouteIDRecord) error {
	_, err := s.client.ScheduleOrderAmendmentExpiry(ctx, &ordersv1.ScheduleOrderAmendmentExpiryRequest{OrderAmendmentId: rec.Status, Details: &ordersv1.ScheduleOrderAmendmentExpiryRequest_Details{Step: rec.RouteID}})
	return err
}

// settleRouteIDLogOnly only logs, for kinds no service takes yet.
type settleRouteIDLogOnly struct{}

func (settleRouteIDLogOnly) Deliver(ctx context.Context, rec settleRouteIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "routeid", rec.RouteID)
	return nil
}

// deliverSettleRouteID hands a record to the sink of its kind.
func deliverSettleRouteID(ctx context.Context, kind string, rec settleRouteIDRecord, conn grpc.ClientConnInterface) error {
	var sink settleRouteIDTarget = settleRouteIDLogOnly{}
	switch kind {
	case "refund-query":
		sink = settleRouteIDRefundQuery{client: paymentsv1.NewRefundQueryServiceClient(conn)}
	case "order-amendment-lifecycle":
		sink = settleRouteIDOrderAmendmentLifecycle{client: ordersv1.NewOrderAmendmentLifecycleServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
