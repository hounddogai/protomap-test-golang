package main

import (
	"context"
	"fmt"
	"log/slog"

	employeeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employeeportal/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportRoleName reads acme.identity.v1.RoleAdminService/TransferRole and hands what it keeps to the sink of its kind.
func exportRoleName(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := identityv1.NewRoleAdminServiceClient(conn)
	got, err := origin.TransferRole(ctx, &identityv1.TransferRoleRequest{RoleId: "default-export-role-name"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.RoleAdminService/TransferRole: %w", err)
	}
	rec := exportRoleNameRecord{
		Name:        text.Normalize(got.GetRole().GetName()),
		RoleID:      got.GetRole().GetRoleId(),
		Status:      text.Normalize(got.GetResult().GetStatus()),
		Description: got.GetRole().GetDescription(),
	}
	return deliverExportRoleName(ctx, "carrier-rate-reporting", rec, conn)
}

// exportRoleNameTarget is where exportRoleName hands each record.
type exportRoleNameTarget interface {
	Forward(ctx context.Context, rec exportRoleNameRecord) error
}

// exportRoleNameRecord is what exportRoleName keeps of each TransferRole response.
type exportRoleNameRecord struct {
	Name        string
	RoleID      string
	Status      string
	Description string
}

// exportRoleNameCarrierRateReporting passes records to acme.shipping.v1.CarrierRateReportingService.
type exportRoleNameCarrierRateReporting struct {
	client shippingv1.CarrierRateReportingServiceClient
}

func (s exportRoleNameCarrierRateReporting) Forward(ctx context.Context, rec exportRoleNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.GenerateCarrierRateReport, &shippingv1.GenerateCarrierRateReportRequest{Reason: rec.Name, Details: &shippingv1.GenerateCarrierRateReportRequest_Details{Cron: rec.Status}})
	return err
}

// exportRoleNamePortalHome hands records to acme.employeeportal.v1.PortalHomeService.
type exportRoleNamePortalHome struct {
	client employeeportalv1.PortalHomeServiceClient
}

func (s exportRoleNamePortalHome) Forward(ctx context.Context, rec exportRoleNameRecord) error {
	_, err := s.client.DeletePortalHome(ctx, &employeeportalv1.DeletePortalHomeRequest{PortalHomeId: rec.Name, Reason: rec.Status})
	return err
}

// exportRoleNameLogOnly only logs, for kinds no service takes yet.
type exportRoleNameLogOnly struct{}

func (exportRoleNameLogOnly) Forward(ctx context.Context, rec exportRoleNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// deliverExportRoleName hands a record to the sink of its kind.
func deliverExportRoleName(ctx context.Context, kind string, rec exportRoleNameRecord, conn grpc.ClientConnInterface) error {
	var sink exportRoleNameTarget = exportRoleNameLogOnly{}
	switch kind {
	case "carrier-rate-reporting":
		sink = exportRoleNameCarrierRateReporting{client: shippingv1.NewCarrierRateReportingServiceClient(conn)}
	case "portal-home":
		sink = exportRoleNamePortalHome{client: employeeportalv1.NewPortalHomeServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
