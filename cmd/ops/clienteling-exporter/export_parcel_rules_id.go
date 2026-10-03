package main

import (
	"context"
	"fmt"
	"log/slog"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	driversv1 "github.com/hounddogai/protomap-test-golang/gen/acme/drivers/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportParcelRulesID reads acme.shipping.v1.ParcelValidationService/GetParcelRules and hands what it keeps to the sink of its kind.
func exportParcelRulesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := shippingv1.NewParcelValidationServiceClient(conn)
	resp, err := upstream.GetParcelRules(ctx, &shippingv1.GetParcelRulesRequest{ParcelId: "main-export-parcel-rules-id"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ParcelValidationService/GetParcelRules: %w", err)
	}
	record := exportParcelRulesIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		ParcelID:      resp.GetParcel().GetParcelId(),
		Code:          resp.GetParcel().GetCode(),
	}
	return dispatchExportParcelRulesID(ctx, "audit-event", record, conn)
}

// exportParcelRulesIDSink is where exportParcelRulesID hands each record.
type exportParcelRulesIDSink interface {
	Push(ctx context.Context, rec exportParcelRulesIDRecord) error
}

// exportParcelRulesIDRecord is what exportParcelRulesID keeps of each GetParcelRules response.
type exportParcelRulesIDRecord struct {
	CorrelationID string
	ParcelID      string
	Code          string
}

// exportParcelRulesIDRedemptionApproval sends records to acme.promotions.v1.RedemptionApprovalService.
type exportParcelRulesIDRedemptionApproval struct {
	client promotionsv1.RedemptionApprovalServiceClient
}

func (s exportParcelRulesIDRedemptionApproval) Push(ctx context.Context, rec exportParcelRulesIDRecord) error {
	_, err := s.client.DelegateRedemptionApproval(ctx, &promotionsv1.DelegateRedemptionApprovalRequest{Details: &promotionsv1.DelegateRedemptionApprovalRequest_Details{ApproverEmail: rec.ParcelID}})
	return err
}

// exportParcelRulesIDDriver writes records to acme.drivers.v1.DriverService.
type exportParcelRulesIDDriver struct{ client driversv1.DriverServiceClient }

func (s exportParcelRulesIDDriver) Push(ctx context.Context, rec exportParcelRulesIDRecord) error {
	_, err := s.client.UpdateDriver(ctx, &driversv1.UpdateDriverRequest{Driver: &driversv1.Driver{DriverId: rec.ParcelID}})
	return err
}

// exportParcelRulesIDAuditEvent sends records to acme.audit.v1.AuditEventService.
type exportParcelRulesIDAuditEvent struct {
	client auditv1.AuditEventServiceClient
}

func (s exportParcelRulesIDAuditEvent) Push(ctx context.Context, rec exportParcelRulesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateAuditEvent, &auditv1.CreateAuditEventRequest{AuditEvent: &auditv1.AuditEvent{Kind: rec.CorrelationID, CorrelationId: rec.ParcelID}, RequestId: rec.Code})
	return err
}

// exportParcelRulesIDLogOnly only logs, for kinds no service takes yet.
type exportParcelRulesIDLogOnly struct{}

func (exportParcelRulesIDLogOnly) Push(ctx context.Context, rec exportParcelRulesIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchExportParcelRulesID picks the writer of a kind and runs it.
func dispatchExportParcelRulesID(ctx context.Context, kind string, rec exportParcelRulesIDRecord, conn grpc.ClientConnInterface) error {
	write := exportParcelRulesIDLogOnly{}.Push
	switch kind {
	case "redemption-approval":
		write = exportParcelRulesIDRedemptionApproval{client: promotionsv1.NewRedemptionApprovalServiceClient(conn)}.Push
	case "driver":
		write = exportParcelRulesIDDriver{client: driversv1.NewDriverServiceClient(conn)}.Push
	case "audit-event":
		write = exportParcelRulesIDAuditEvent{client: auditv1.NewAuditEventServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
