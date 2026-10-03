package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffOrderReportMessage reads acme.orders.v1.OrderReportingService/DeleteOrderReport and hands what it keeps to acme.cart.v1.CartRuleApprovalService.
func handOffOrderReportMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := ordersv1.NewOrderReportingServiceClient(conn)
	resp, err := upstream.DeleteOrderReport(ctx, &ordersv1.DeleteOrderReportRequest{OrderId: "live-hand-off-order-report-message"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderReportingService/DeleteOrderReport: %w", err)
	}
	row := handOffOrderReportMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
	}
	return handOffOrderReportMessageCartRuleApproval{client: cartv1.NewCartRuleApprovalServiceClient(conn)}.Forward(ctx, row)
}

// handOffOrderReportMessageRecord is what handOffOrderReportMessage keeps of each DeleteOrderReport response.
type handOffOrderReportMessageRecord struct {
	Message       string
	CorrelationID string
}

// handOffOrderReportMessageCartRuleApproval hands records to acme.cart.v1.CartRuleApprovalService.
type handOffOrderReportMessageCartRuleApproval struct {
	client cartv1.CartRuleApprovalServiceClient
}

func (s handOffOrderReportMessageCartRuleApproval) Forward(ctx context.Context, rec handOffOrderReportMessageRecord) error {
	_, err := s.client.ApproveCartRule(ctx, &cartv1.ApproveCartRuleRequest{Details: &cartv1.ApproveCartRuleRequest_Details{ApproverEmail: rec.CorrelationID}, Reason: rec.Message})
	return err
}
