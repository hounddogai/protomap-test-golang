package main

import (
	"context"
	"fmt"
	"log/slog"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	dispatchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/dispatch/v1"
	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorPreferenceMessage reads acme.customers.v1.PreferenceValidationService/ValidatePreference and hands what it keeps to the sink of its kind.
func mirrorPreferenceMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := customersv1.NewPreferenceValidationServiceClient(conn)
	resp, err := upstream.ValidatePreference(ctx, &customersv1.ValidatePreferenceRequest{Reason: "primary-mirror-preference-message"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.PreferenceValidationService/ValidatePreference: %w", err)
	}
	record := mirrorPreferenceMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Status:        text.Normalize(resp.GetResult().GetStatus()),
	}
	return dispatchMirrorPreferenceMessage(ctx, "payment-intent-approval", record, conn)
}

// mirrorPreferenceMessageWriter is where mirrorPreferenceMessage hands each record.
type mirrorPreferenceMessageWriter interface {
	Send(ctx context.Context, rec mirrorPreferenceMessageRecord) error
}

// mirrorPreferenceMessageRecord is what mirrorPreferenceMessage keeps of each ValidatePreference response.
type mirrorPreferenceMessageRecord struct {
	Message       string
	CorrelationID string
	Status        string
}

// mirrorPreferenceMessageFuelCard sends records to acme.fuel.v1.FuelCardService.
type mirrorPreferenceMessageFuelCard struct{ client fuelv1.FuelCardServiceClient }

func (s mirrorPreferenceMessageFuelCard) Send(ctx context.Context, rec mirrorPreferenceMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchFuelCards, &fuelv1.SearchFuelCardsRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}, Filter: &fuelv1.SearchFuelCardsRequest_Filter{Query: rec.Status}})
	return err
}

// mirrorPreferenceMessagePaymentIntentApproval sends records to acme.checkout.v1.PaymentIntentApprovalService.
type mirrorPreferenceMessagePaymentIntentApproval struct {
	client checkoutv1.PaymentIntentApprovalServiceClient
}

func (s mirrorPreferenceMessagePaymentIntentApproval) Send(ctx context.Context, rec mirrorPreferenceMessageRecord) error {
	_, err := s.client.RecallPaymentIntent(ctx, &checkoutv1.RecallPaymentIntentRequest{PaymentIntentId: rec.Status, Details: &checkoutv1.RecallPaymentIntentRequest_Details{ApproverEmail: rec.CorrelationID}, Reason: rec.Message})
	return err
}

// mirrorPreferenceMessageAuditEvent writes records to acme.audit.v1.AuditEventService.
type mirrorPreferenceMessageAuditEvent struct {
	client auditv1.AuditEventServiceClient
}

func (s mirrorPreferenceMessageAuditEvent) Send(ctx context.Context, rec mirrorPreferenceMessageRecord) error {
	_, err := s.client.GetAuditEvent(ctx, &auditv1.GetAuditEventRequest{AuditEventId: rec.Message})
	return err
}

// mirrorPreferenceMessageDispatchOrderQuery writes records to acme.dispatch.v1.DispatchOrderQueryService.
type mirrorPreferenceMessageDispatchOrderQuery struct {
	client dispatchv1.DispatchOrderQueryServiceClient
}

func (s mirrorPreferenceMessageDispatchOrderQuery) Send(ctx context.Context, rec mirrorPreferenceMessageRecord) error {
	_, err := s.client.BrowseDispatchOrders(ctx, &dispatchv1.BrowseDispatchOrdersRequest{OrderBy: rec.CorrelationID})
	return err
}

// mirrorPreferenceMessageLogOnly only logs, for kinds no service takes yet.
type mirrorPreferenceMessageLogOnly struct{}

func (mirrorPreferenceMessageLogOnly) Send(ctx context.Context, rec mirrorPreferenceMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchMirrorPreferenceMessage picks the writer of a kind and runs it.
func dispatchMirrorPreferenceMessage(ctx context.Context, kind string, rec mirrorPreferenceMessageRecord, conn grpc.ClientConnInterface) error {
	write := mirrorPreferenceMessageLogOnly{}.Send
	switch kind {
	case "fuel-card":
		write = mirrorPreferenceMessageFuelCard{client: fuelv1.NewFuelCardServiceClient(conn)}.Send
	case "payment-intent-approval":
		write = mirrorPreferenceMessagePaymentIntentApproval{client: checkoutv1.NewPaymentIntentApprovalServiceClient(conn)}.Send
	case "audit-event":
		write = mirrorPreferenceMessageAuditEvent{client: auditv1.NewAuditEventServiceClient(conn)}.Send
	case "dispatch-order-query":
		write = mirrorPreferenceMessageDispatchOrderQuery{client: dispatchv1.NewDispatchOrderQueryServiceClient(conn)}.Send
	}
	return write(ctx, rec)
}
