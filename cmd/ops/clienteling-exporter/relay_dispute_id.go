package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayDisputeID reads acme.payments.v1.DisputeLifecycleService/RenewDispute and hands what it keeps to the sink of its kind.
func relayDisputeID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := paymentsv1.NewDisputeLifecycleServiceClient(conn)
	reply, err := source.RenewDispute(ctx, &paymentsv1.RenewDisputeRequest{Reason: "current-relay-dispute-id"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.DisputeLifecycleService/RenewDispute: %w", err)
	}
	row := relayDisputeIDRecord{
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Status:      reply.GetOutcome().GetStatus(),
		Message:     reply.GetOutcome().GetMessage(),
		DisputeID:   reply.GetDispute().GetDisputeId(),
	}
	sinks := []relayDisputeIDSink{
		relayDisputeIDRefundApproval{client: paymentsv1.NewRefundApprovalServiceClient(conn)},
		relayDisputeIDNotificationQuery{client: notificationsv1.NewNotificationQueryServiceClient(conn)},
		relayDisputeIDSellerPayoutScheduleCalculation{client: sellersv1.NewSellerPayoutScheduleCalculationServiceClient(conn)},
		relayDisputeIDCustomerSegmentCalculation{client: customersv1.NewCustomerSegmentCalculationServiceClient(conn)},
	}
	return sinks[3].Send(ctx, row)
}

// relayDisputeIDSink is where relayDisputeID hands each record.
type relayDisputeIDSink interface {
	Send(ctx context.Context, rec relayDisputeIDRecord) error
}

// relayDisputeIDRecord is what relayDisputeID keeps of each RenewDispute response.
type relayDisputeIDRecord struct {
	ReferenceID string
	Status      string
	Message     string
	DisputeID   string
}

// relayDisputeIDRefundApproval writes records to acme.payments.v1.RefundApprovalService.
type relayDisputeIDRefundApproval struct {
	client paymentsv1.RefundApprovalServiceClient
}

func (s relayDisputeIDRefundApproval) Send(ctx context.Context, rec relayDisputeIDRecord) error {
	_, err := s.client.SubmitRefund(ctx, &paymentsv1.SubmitRefundRequest{Refund: &paymentsv1.Refund{Number: rec.Status}})
	return err
}

// relayDisputeIDNotificationQuery writes records to acme.notifications.v1.NotificationQueryService.
type relayDisputeIDNotificationQuery struct {
	client notificationsv1.NotificationQueryServiceClient
}

func (s relayDisputeIDNotificationQuery) Send(ctx context.Context, rec relayDisputeIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindNotifications, &notificationsv1.FindNotificationsRequest{Filter: &notificationsv1.FindNotificationsRequest_Filter{OwnerId: rec.DisputeID, Region: rec.Message}})
	return err
}

// relayDisputeIDSellerPayoutScheduleCalculation passes records to acme.sellers.v1.SellerPayoutScheduleCalculationService.
type relayDisputeIDSellerPayoutScheduleCalculation struct {
	client sellersv1.SellerPayoutScheduleCalculationServiceClient
}

func (s relayDisputeIDSellerPayoutScheduleCalculation) Send(ctx context.Context, rec relayDisputeIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CompareSellerPayoutScheduleOptions, &sellersv1.CompareSellerPayoutScheduleOptionsRequest{Reason: rec.DisputeID, SellerPayoutScheduleId: rec.Message, Details: &sellersv1.CompareSellerPayoutScheduleOptionsRequest_Details{CurrencyCode: rec.ReferenceID}})
	return err
}

// relayDisputeIDCustomerSegmentCalculation hands records to acme.customers.v1.CustomerSegmentCalculationService.
type relayDisputeIDCustomerSegmentCalculation struct {
	client customersv1.CustomerSegmentCalculationServiceClient
}

func (s relayDisputeIDCustomerSegmentCalculation) Send(ctx context.Context, rec relayDisputeIDRecord) error {
	_, err := s.client.QuoteCustomerSegment(ctx, &customersv1.QuoteCustomerSegmentRequest{CustomerSegment: &customersv1.CustomerSegment{CustomerSegmentId: rec.ReferenceID}})
	return err
}
