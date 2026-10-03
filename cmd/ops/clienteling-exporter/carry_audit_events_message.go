package main

import (
	"context"
	"fmt"
	"log/slog"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryAuditEventsMessage reads acme.audit.v1.AuditEventQueryService/ResolveAuditEvents and hands what it keeps to the sink of its kind.
func carryAuditEventsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := auditv1.NewAuditEventQueryServiceClient(conn)
	resp, err := source.ResolveAuditEvents(ctx, &auditv1.ResolveAuditEventsRequest{})
	if err != nil {
		return fmt.Errorf("acme.audit.v1.AuditEventQueryService/ResolveAuditEvents: %w", err)
	}
	row := carryAuditEventsMessageRecord{
		Message:       text.Normalize(resp.GetResult().GetMessage()),
		Status:        resp.GetResult().GetStatus(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return dispatchCarryAuditEventsMessage(ctx, "tracking-event-approval", row, conn)
}

// carryAuditEventsMessageTarget is where carryAuditEventsMessage hands each record.
type carryAuditEventsMessageTarget interface {
	Forward(ctx context.Context, rec carryAuditEventsMessageRecord) error
}

// carryAuditEventsMessageRecord is what carryAuditEventsMessage keeps of each ResolveAuditEvents response.
type carryAuditEventsMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
}

// carryAuditEventsMessageTrackingEventApproval passes records to acme.shipping.v1.TrackingEventApprovalService.
type carryAuditEventsMessageTrackingEventApproval struct {
	client shippingv1.TrackingEventApprovalServiceClient
}

func (s carryAuditEventsMessageTrackingEventApproval) Forward(ctx context.Context, rec carryAuditEventsMessageRecord) error {
	_, err := s.client.EscalateTrackingEvent(ctx, &shippingv1.EscalateTrackingEventRequest{Details: &shippingv1.EscalateTrackingEventRequest_Details{ApproverEmail: rec.CorrelationID}, TrackingEvent: &shippingv1.TrackingEvent{Source: rec.Message}})
	return err
}

// carryAuditEventsMessageProductVariantLifecycle writes records to acme.catalog.v1.ProductVariantLifecycleService.
type carryAuditEventsMessageProductVariantLifecycle struct {
	client catalogv1.ProductVariantLifecycleServiceClient
}

func (s carryAuditEventsMessageProductVariantLifecycle) Forward(ctx context.Context, rec carryAuditEventsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReinstateProductVariant, &catalogv1.ReinstateProductVariantRequest{Reason: rec.CorrelationID})
	return err
}

// carryAuditEventsMessageLogOnly only logs, for kinds no service takes yet.
type carryAuditEventsMessageLogOnly struct{}

func (carryAuditEventsMessageLogOnly) Forward(ctx context.Context, rec carryAuditEventsMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchCarryAuditEventsMessage picks the writer of a kind and runs it.
func dispatchCarryAuditEventsMessage(ctx context.Context, kind string, rec carryAuditEventsMessageRecord, conn grpc.ClientConnInterface) error {
	write := carryAuditEventsMessageLogOnly{}.Forward
	switch kind {
	case "tracking-event-approval":
		write = carryAuditEventsMessageTrackingEventApproval{client: shippingv1.NewTrackingEventApprovalServiceClient(conn)}.Forward
	case "product-variant-lifecycle":
		write = carryAuditEventsMessageProductVariantLifecycle{client: catalogv1.NewProductVariantLifecycleServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
