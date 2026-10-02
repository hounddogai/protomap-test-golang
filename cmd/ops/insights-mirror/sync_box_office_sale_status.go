package main

import (
	"context"
	"fmt"
	"log/slog"

	appointmentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/appointments/v1"
	boxofficev1 "github.com/hounddogai/protomap-test-golang/gen/acme/boxoffice/v1"
	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncBoxOfficeSaleStatus reads acme.boxoffice.v1.BoxOfficeSaleService/DeleteBoxOfficeSale and hands what it keeps to the sink of its kind.
func syncBoxOfficeSaleStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := boxofficev1.NewBoxOfficeSaleServiceClient(conn)
	found, err := upstream.DeleteBoxOfficeSale(ctx, &boxofficev1.DeleteBoxOfficeSaleRequest{BoxOfficeSaleId: "nightly-sync-box-office-sale-status"})
	if err != nil {
		return fmt.Errorf("acme.boxoffice.v1.BoxOfficeSaleService/DeleteBoxOfficeSale: %w", err)
	}
	record := syncBoxOfficeSaleStatusRecord{
		Status:  found.GetResult().GetStatus(),
		Message: found.GetResult().GetMessage(),
	}
	return dispatchSyncBoxOfficeSaleStatus(ctx, "broadcast", record, conn)
}

// syncBoxOfficeSaleStatusTarget is where syncBoxOfficeSaleStatus hands each record.
type syncBoxOfficeSaleStatusTarget interface {
	Write(ctx context.Context, rec syncBoxOfficeSaleStatusRecord) error
}

// syncBoxOfficeSaleStatusRecord is what syncBoxOfficeSaleStatus keeps of each DeleteBoxOfficeSale response.
type syncBoxOfficeSaleStatusRecord struct {
	Status  string
	Message string
}

// syncBoxOfficeSaleStatusAppointmentQuery sends records to acme.appointments.v1.AppointmentQueryService.
type syncBoxOfficeSaleStatusAppointmentQuery struct {
	client appointmentsv1.AppointmentQueryServiceClient
}

func (s syncBoxOfficeSaleStatusAppointmentQuery) Write(ctx context.Context, rec syncBoxOfficeSaleStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindAppointments, &appointmentsv1.FindAppointmentsRequest{Filter: &appointmentsv1.FindAppointmentsRequest_Filter{Region: rec.Message}})
	return err
}

// syncBoxOfficeSaleStatusBroadcast passes records to acme.broadcasts.v1.BroadcastService.
type syncBoxOfficeSaleStatusBroadcast struct {
	client broadcastsv1.BroadcastServiceClient
}

func (s syncBoxOfficeSaleStatusBroadcast) Write(ctx context.Context, rec syncBoxOfficeSaleStatusRecord) error {
	_, err := s.client.DeleteBroadcast(ctx, &broadcastsv1.DeleteBroadcastRequest{BroadcastId: rec.Status, Etag: rec.Message})
	return err
}

// syncBoxOfficeSaleStatusSellerScorecardReporting sends records to acme.sellers.v1.SellerScorecardReportingService.
type syncBoxOfficeSaleStatusSellerScorecardReporting struct {
	client sellersv1.SellerScorecardReportingServiceClient
}

func (s syncBoxOfficeSaleStatusSellerScorecardReporting) Write(ctx context.Context, rec syncBoxOfficeSaleStatusRecord) error {
	_, err := s.client.FetchSellerScorecardReport(ctx, &sellersv1.FetchSellerScorecardReportRequest{SellerScorecardId: rec.Status})
	return err
}

// syncBoxOfficeSaleStatusCheckoutSessionWorkflow writes records to acme.checkout.v1.CheckoutSessionWorkflowService.
type syncBoxOfficeSaleStatusCheckoutSessionWorkflow struct {
	client checkoutv1.CheckoutSessionWorkflowServiceClient
}

func (s syncBoxOfficeSaleStatusCheckoutSessionWorkflow) Write(ctx context.Context, rec syncBoxOfficeSaleStatusRecord) error {
	_, err := s.client.ListCheckoutSessionWorkflows(ctx, &checkoutv1.ListCheckoutSessionWorkflowsRequest{Filter: &checkoutv1.ListCheckoutSessionWorkflowsRequest_Filter{Query: rec.Status}, OrderBy: rec.Message})
	return err
}

// syncBoxOfficeSaleStatusLogOnly only logs, for kinds no service takes yet.
type syncBoxOfficeSaleStatusLogOnly struct{}

func (syncBoxOfficeSaleStatusLogOnly) Write(ctx context.Context, rec syncBoxOfficeSaleStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchSyncBoxOfficeSaleStatus picks the writer of a kind and runs it.
func dispatchSyncBoxOfficeSaleStatus(ctx context.Context, kind string, rec syncBoxOfficeSaleStatusRecord, conn grpc.ClientConnInterface) error {
	write := syncBoxOfficeSaleStatusLogOnly{}.Write
	switch kind {
	case "appointment-query":
		write = syncBoxOfficeSaleStatusAppointmentQuery{client: appointmentsv1.NewAppointmentQueryServiceClient(conn)}.Write
	case "broadcast":
		write = syncBoxOfficeSaleStatusBroadcast{client: broadcastsv1.NewBroadcastServiceClient(conn)}.Write
	case "seller-scorecard-reporting":
		write = syncBoxOfficeSaleStatusSellerScorecardReporting{client: sellersv1.NewSellerScorecardReportingServiceClient(conn)}.Write
	case "checkout-session-workflow":
		write = syncBoxOfficeSaleStatusCheckoutSessionWorkflow{client: checkoutv1.NewCheckoutSessionWorkflowServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
