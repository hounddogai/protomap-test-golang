package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// propagatePaymentInstrumentRatesID reads acme.payments.v1.PaymentInstrumentCalculationService/GetPaymentInstrumentRates and hands what it keeps to the sink of its kind.
func propagatePaymentInstrumentRatesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := paymentsv1.NewPaymentInstrumentCalculationServiceClient(conn)
	reply, err := source.GetPaymentInstrumentRates(ctx, &paymentsv1.GetPaymentInstrumentRatesRequest{PaymentInstrumentId: "default-propagate-payment-instrument-rates-id"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentInstrumentCalculationService/GetPaymentInstrumentRates: %w", err)
	}
	row := propagatePaymentInstrumentRatesIDRecord{
		PaymentInstrumentID: reply.GetPaymentInstrument().GetPaymentInstrumentId(),
		CorrelationID:       text.Normalize(reply.GetResult().GetCorrelationId()),
		Message:             reply.GetResult().GetMessage(),
		Status:              reply.GetResult().GetStatus(),
	}
	sinks := map[string]propagatePaymentInstrumentRatesIDTarget{
		"customer-segment-sync":   propagatePaymentInstrumentRatesIDCustomerSegmentSync{client: customersv1.NewCustomerSegmentSyncServiceClient(conn)},
		"notification-validation": propagatePaymentInstrumentRatesIDNotificationValidation{client: notificationsv1.NewNotificationValidationServiceClient(conn)},
		"shift-query":             propagatePaymentInstrumentRatesIDShiftQuery{client: schedulingv1.NewShiftQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "customer-segment-sync" {
			continue
		}
		if err := sink.Deliver(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// propagatePaymentInstrumentRatesIDTarget is where propagatePaymentInstrumentRatesID hands each record.
type propagatePaymentInstrumentRatesIDTarget interface {
	Deliver(ctx context.Context, rec propagatePaymentInstrumentRatesIDRecord) error
}

// propagatePaymentInstrumentRatesIDRecord is what propagatePaymentInstrumentRatesID keeps of each GetPaymentInstrumentRates response.
type propagatePaymentInstrumentRatesIDRecord struct {
	PaymentInstrumentID string
	CorrelationID       string
	Message             string
	Status              string
}

// propagatePaymentInstrumentRatesIDCustomerSegmentSync writes records to acme.customers.v1.CustomerSegmentSyncService.
type propagatePaymentInstrumentRatesIDCustomerSegmentSync struct {
	client customersv1.CustomerSegmentSyncServiceClient
}

func (s propagatePaymentInstrumentRatesIDCustomerSegmentSync) Deliver(ctx context.Context, rec propagatePaymentInstrumentRatesIDRecord) error {
	_, err := s.client.PullCustomerSegments(ctx, &customersv1.PullCustomerSegmentsRequest{CustomerSegmentId: rec.Message, Details: &customersv1.PullCustomerSegmentsRequest_Details{Checksum: rec.Status}})
	return err
}

// propagatePaymentInstrumentRatesIDNotificationValidation passes records to acme.notifications.v1.NotificationValidationService.
type propagatePaymentInstrumentRatesIDNotificationValidation struct {
	client notificationsv1.NotificationValidationServiceClient
}

func (s propagatePaymentInstrumentRatesIDNotificationValidation) Deliver(ctx context.Context, rec propagatePaymentInstrumentRatesIDRecord) error {
	_, err := s.client.PreviewNotification(ctx, &notificationsv1.PreviewNotificationRequest{Notification: &notificationsv1.Notification{Subject: rec.CorrelationID}})
	return err
}

// propagatePaymentInstrumentRatesIDShiftQuery hands records to acme.scheduling.v1.ShiftQueryService.
type propagatePaymentInstrumentRatesIDShiftQuery struct {
	client schedulingv1.ShiftQueryServiceClient
}

func (s propagatePaymentInstrumentRatesIDShiftQuery) Deliver(ctx context.Context, rec propagatePaymentInstrumentRatesIDRecord) error {
	_, err := s.client.PeekShift(ctx, &schedulingv1.PeekShiftRequest{ShiftId: rec.Message})
	return err
}
