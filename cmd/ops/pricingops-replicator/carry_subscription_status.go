package main

import (
	"context"
	"fmt"
	"log/slog"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carrySubscriptionStatus reads acme.subscriptions.v1.SubscriptionApprovalService/RecallSubscription and hands what it keeps to the sink of its kind.
func carrySubscriptionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := subscriptionsv1.NewSubscriptionApprovalServiceClient(conn)
	resp, err := source.RecallSubscription(ctx, &subscriptionsv1.RecallSubscriptionRequest{Reason: "primary-carry-subscription-status"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.SubscriptionApprovalService/RecallSubscription: %w", err)
	}
	entry := carrySubscriptionStatusRecord{
		Status:        resp.GetResult().GetStatus(),
		OutcomeStatus: resp.GetOutcome().GetStatus(),
	}
	return dispatchCarrySubscriptionStatus(ctx, "payout-lifecycle", entry, conn)
}

// carrySubscriptionStatusTarget is where carrySubscriptionStatus hands each record.
type carrySubscriptionStatusTarget interface {
	Deliver(ctx context.Context, rec carrySubscriptionStatusRecord) error
}

// carrySubscriptionStatusRecord is what carrySubscriptionStatus keeps of each RecallSubscription response.
type carrySubscriptionStatusRecord struct {
	Status        string
	OutcomeStatus string
}

// carrySubscriptionStatusStockReservationQuery hands records to acme.inventory.v1.StockReservationQueryService.
type carrySubscriptionStatusStockReservationQuery struct {
	client inventoryv1.StockReservationQueryServiceClient
}

func (s carrySubscriptionStatusStockReservationQuery) Deliver(ctx context.Context, rec carrySubscriptionStatusRecord) error {
	_, err := s.client.BrowseStockReservations(ctx, &inventoryv1.BrowseStockReservationsRequest{Page: &commonv1.PageRequest{PageToken: rec.OutcomeStatus}, Filter: &inventoryv1.BrowseStockReservationsRequest_Filter{OwnerId: rec.Status}})
	return err
}

// carrySubscriptionStatusAuditEventValidation passes records to acme.audit.v1.AuditEventValidationService.
type carrySubscriptionStatusAuditEventValidation struct {
	client auditv1.AuditEventValidationServiceClient
}

func (s carrySubscriptionStatusAuditEventValidation) Deliver(ctx context.Context, rec carrySubscriptionStatusRecord) error {
	_, err := s.client.ValidateAuditEvent(ctx, &auditv1.ValidateAuditEventRequest{AuditEvent: &auditv1.AuditEvent{CorrelationId: rec.Status}, AuditEventId: rec.OutcomeStatus})
	return err
}

// carrySubscriptionStatusPayoutLifecycle hands records to acme.payments.v1.PayoutLifecycleService.
type carrySubscriptionStatusPayoutLifecycle struct {
	client paymentsv1.PayoutLifecycleServiceClient
}

func (s carrySubscriptionStatusPayoutLifecycle) Deliver(ctx context.Context, rec carrySubscriptionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SchedulePayoutExpiry, &paymentsv1.SchedulePayoutExpiryRequest{Reason: rec.Status})
	return err
}

// carrySubscriptionStatusLogOnly only logs, for kinds no service takes yet.
type carrySubscriptionStatusLogOnly struct{}

func (carrySubscriptionStatusLogOnly) Deliver(ctx context.Context, rec carrySubscriptionStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchCarrySubscriptionStatus picks the writer of a kind and runs it.
func dispatchCarrySubscriptionStatus(ctx context.Context, kind string, rec carrySubscriptionStatusRecord, conn grpc.ClientConnInterface) error {
	write := carrySubscriptionStatusLogOnly{}.Deliver
	switch kind {
	case "stock-reservation-query":
		write = carrySubscriptionStatusStockReservationQuery{client: inventoryv1.NewStockReservationQueryServiceClient(conn)}.Deliver
	case "audit-event-validation":
		write = carrySubscriptionStatusAuditEventValidation{client: auditv1.NewAuditEventValidationServiceClient(conn)}.Deliver
	case "payout-lifecycle":
		write = carrySubscriptionStatusPayoutLifecycle{client: paymentsv1.NewPayoutLifecycleServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
