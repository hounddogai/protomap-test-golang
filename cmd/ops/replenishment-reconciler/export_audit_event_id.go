package main

import (
	"context"
	"fmt"
	"log/slog"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"google.golang.org/grpc"
)

// exportAuditEventID reads acme.audit.v1.AuditEventService/DeleteAuditEvent and hands what it keeps to the sink of its kind.
func exportAuditEventID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := auditv1.NewAuditEventServiceClient(conn)
	resp, err := source.DeleteAuditEvent(ctx, &auditv1.DeleteAuditEventRequest{Reason: "current-export-audit-event-id"})
	if err != nil {
		return fmt.Errorf("acme.audit.v1.AuditEventService/DeleteAuditEvent: %w", err)
	}
	entry := exportAuditEventIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Status:        resp.GetResult().GetStatus(),
	}
	return deliverExportAuditEventID(ctx, "storage-bin-approval", entry, conn)
}

// exportAuditEventIDWriter is where exportAuditEventID hands each record.
type exportAuditEventIDWriter interface {
	Push(ctx context.Context, rec exportAuditEventIDRecord) error
}

// exportAuditEventIDRecord is what exportAuditEventID keeps of each DeleteAuditEvent response.
type exportAuditEventIDRecord struct {
	CorrelationID string
	Status        string
}

// exportAuditEventIDFulfillment sends records to acme.fulfillment.v1.FulfillmentService.
type exportAuditEventIDFulfillment struct {
	client fulfillmentv1.FulfillmentServiceClient
}

func (s exportAuditEventIDFulfillment) Push(ctx context.Context, rec exportAuditEventIDRecord) error {
	_, err := s.client.SearchFulfillments(ctx, &fulfillmentv1.SearchFulfillmentsRequest{Filter: &fulfillmentv1.SearchFulfillmentsRequest_Filter{OwnerId: rec.CorrelationID}})
	return err
}

// exportAuditEventIDRoleAdmin sends records to acme.identity.v1.RoleAdminService.
type exportAuditEventIDRoleAdmin struct {
	client identityv1.RoleAdminServiceClient
}

func (s exportAuditEventIDRoleAdmin) Push(ctx context.Context, rec exportAuditEventIDRecord) error {
	_, err := s.client.LockRole(ctx, &identityv1.LockRoleRequest{RoleId: rec.Status})
	return err
}

// exportAuditEventIDStorageBinApproval sends records to acme.warehousing.v1.StorageBinApprovalService.
type exportAuditEventIDStorageBinApproval struct {
	client warehousingv1.StorageBinApprovalServiceClient
}

func (s exportAuditEventIDStorageBinApproval) Push(ctx context.Context, rec exportAuditEventIDRecord) error {
	_, err := s.client.DelegateStorageBinApproval(ctx, &warehousingv1.DelegateStorageBinApprovalRequest{StorageBin: &warehousingv1.StorageBin{Name: rec.Status}})
	return err
}

// exportAuditEventIDLogOnly only logs, for kinds no service takes yet.
type exportAuditEventIDLogOnly struct{}

func (exportAuditEventIDLogOnly) Push(ctx context.Context, rec exportAuditEventIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverExportAuditEventID hands a record to the sink of its kind.
func deliverExportAuditEventID(ctx context.Context, kind string, rec exportAuditEventIDRecord, conn grpc.ClientConnInterface) error {
	var sink exportAuditEventIDWriter = exportAuditEventIDLogOnly{}
	switch kind {
	case "fulfillment":
		sink = exportAuditEventIDFulfillment{client: fulfillmentv1.NewFulfillmentServiceClient(conn)}
	case "role-admin":
		sink = exportAuditEventIDRoleAdmin{client: identityv1.NewRoleAdminServiceClient(conn)}
	case "storage-bin-approval":
		sink = exportAuditEventIDStorageBinApproval{client: warehousingv1.NewStorageBinApprovalServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
