package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"google.golang.org/grpc"
)

// syncPaymentStatus reads acme.payments.v1.PaymentService/ClonePayment and hands what it keeps to the sink of its kind.
func syncPaymentStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := paymentsv1.NewPaymentServiceClient(conn)
	found, err := origin.ClonePayment(ctx, &paymentsv1.ClonePaymentRequest{RequestId: "live-sync-payment-status"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentService/ClonePayment: %w", err)
	}
	rec := syncPaymentStatusRecord{
		Status:        found.GetResult().GetStatus(),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	return deliverSyncPaymentStatus(ctx, "session-notification", rec, conn)
}

// syncPaymentStatusDestination is where syncPaymentStatus hands each record.
type syncPaymentStatusDestination interface {
	Send(ctx context.Context, rec syncPaymentStatusRecord) error
}

// syncPaymentStatusRecord is what syncPaymentStatus keeps of each ClonePayment response.
type syncPaymentStatusRecord struct {
	Status        string
	CorrelationID string
}

// syncPaymentStatusCustomerSegmentSync hands records to acme.customers.v1.CustomerSegmentSyncService.
type syncPaymentStatusCustomerSegmentSync struct {
	client customersv1.CustomerSegmentSyncServiceClient
}

func (s syncPaymentStatusCustomerSegmentSync) Send(ctx context.Context, rec syncPaymentStatusRecord) error {
	_, err := s.client.ListCustomerSegmentConflicts(ctx, &customersv1.ListCustomerSegmentConflictsRequest{OrderBy: rec.CorrelationID, Filter: &customersv1.ListCustomerSegmentConflictsRequest_Filter{Region: rec.Status}})
	return err
}

// syncPaymentStatusHouseholdLifecycle hands records to acme.customers.v1.HouseholdLifecycleService.
type syncPaymentStatusHouseholdLifecycle struct {
	client customersv1.HouseholdLifecycleServiceClient
}

func (s syncPaymentStatusHouseholdLifecycle) Send(ctx context.Context, rec syncPaymentStatusRecord) error {
	_, err := s.client.GetHouseholdLifecycle(ctx, &customersv1.GetHouseholdLifecycleRequest{HouseholdId: rec.Status})
	return err
}

// syncPaymentStatusSessionNotification passes records to acme.identity.v1.SessionNotificationService.
type syncPaymentStatusSessionNotification struct {
	client identityv1.SessionNotificationServiceClient
}

func (s syncPaymentStatusSessionNotification) Send(ctx context.Context, rec syncPaymentStatusRecord) error {
	_, err := s.client.SendSessionTestNotice(ctx, &identityv1.SendSessionTestNoticeRequest{Details: &identityv1.SendSessionTestNoticeRequest_Details{TemplateId: rec.Status, Channel: rec.CorrelationID}})
	return err
}

// syncPaymentStatusLogOnly only logs, for kinds no service takes yet.
type syncPaymentStatusLogOnly struct{}

func (syncPaymentStatusLogOnly) Send(ctx context.Context, rec syncPaymentStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverSyncPaymentStatus hands a record to the sink of its kind.
func deliverSyncPaymentStatus(ctx context.Context, kind string, rec syncPaymentStatusRecord, conn grpc.ClientConnInterface) error {
	var sink syncPaymentStatusDestination = syncPaymentStatusLogOnly{}
	switch kind {
	case "customer-segment-sync":
		sink = syncPaymentStatusCustomerSegmentSync{client: customersv1.NewCustomerSegmentSyncServiceClient(conn)}
	case "household-lifecycle":
		sink = syncPaymentStatusHouseholdLifecycle{client: customersv1.NewHouseholdLifecycleServiceClient(conn)}
	case "session-notification":
		sink = syncPaymentStatusSessionNotification{client: identityv1.NewSessionNotificationServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
