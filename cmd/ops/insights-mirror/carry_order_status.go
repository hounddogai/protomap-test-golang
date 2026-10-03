package main

import (
	"context"
	"fmt"

	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryOrderStatus reads acme.orders.v1.OrderService/GetOrder and hands what it keeps to acme.loyalty.v1.TierCalculationService.
func carryOrderStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := ordersv1.NewOrderServiceClient(conn)
	reply, err := upstream.GetOrder(ctx, &ordersv1.GetOrderRequest{OrderId: "main-carry-order-status"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderService/GetOrder: %w", err)
	}
	entry := carryOrderStatusRecord{
		Status:        reply.GetResult().GetStatus(),
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
	}
	return carryOrderStatusTierCalculation{client: loyaltyv1.NewTierCalculationServiceClient(conn)}.Push(ctx, entry)
}

// carryOrderStatusRecord is what carryOrderStatus keeps of each GetOrder response.
type carryOrderStatusRecord struct {
	Status        string
	CorrelationID string
}

// carryOrderStatusTierCalculation hands records to acme.loyalty.v1.TierCalculationService.
type carryOrderStatusTierCalculation struct {
	client loyaltyv1.TierCalculationServiceClient
}

func (s carryOrderStatusTierCalculation) Push(ctx context.Context, rec carryOrderStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SimulateTier, &loyaltyv1.SimulateTierRequest{Details: &loyaltyv1.SimulateTierRequest_Details{CurrencyCode: rec.CorrelationID}, Reason: rec.Status})
	return err
}
