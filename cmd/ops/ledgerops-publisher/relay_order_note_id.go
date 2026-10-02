package main

import (
	"context"
	"fmt"

	appointmentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/appointments/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	expensesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/expenses/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayOrderNoteID reads acme.orders.v1.OrderNoteCalculationService/EstimateOrderNote and hands what it keeps to the sink of its kind.
func relayOrderNoteID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ordersv1.NewOrderNoteCalculationServiceClient(conn)
	resp, err := source.EstimateOrderNote(ctx, &ordersv1.EstimateOrderNoteRequest{Reason: "current-relay-order-note-id"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderNoteCalculationService/EstimateOrderNote: %w", err)
	}
	rec := relayOrderNoteIDRecord{
		OrderNoteID:   resp.GetOrderNote().GetOrderNoteId(),
		Kind:          resp.GetOrderNote().GetKind(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		CurrencyCode:  resp.GetBreakdown().GetCurrencyCode(),
	}
	sinks := []relayOrderNoteIDSink{
		relayOrderNoteIDAppointmentQuery{client: appointmentsv1.NewAppointmentQueryServiceClient(conn)},
		relayOrderNoteIDExpenseReport{client: expensesv1.NewExpenseReportServiceClient(conn)},
	}
	return sinks[0].Deliver(ctx, rec)
}

// relayOrderNoteIDSink is where relayOrderNoteID hands each record.
type relayOrderNoteIDSink interface {
	Deliver(ctx context.Context, rec relayOrderNoteIDRecord) error
}

// relayOrderNoteIDRecord is what relayOrderNoteID keeps of each EstimateOrderNote response.
type relayOrderNoteIDRecord struct {
	OrderNoteID   string
	Kind          string
	CorrelationID string
	CurrencyCode  string
}

// relayOrderNoteIDAppointmentQuery sends records to acme.appointments.v1.AppointmentQueryService.
type relayOrderNoteIDAppointmentQuery struct {
	client appointmentsv1.AppointmentQueryServiceClient
}

func (s relayOrderNoteIDAppointmentQuery) Deliver(ctx context.Context, rec relayOrderNoteIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseAppointments, &appointmentsv1.BrowseAppointmentsRequest{Page: &commonv1.PageRequest{PageToken: rec.OrderNoteID}})
	return err
}

// relayOrderNoteIDExpenseReport writes records to acme.expenses.v1.ExpenseReportService.
type relayOrderNoteIDExpenseReport struct {
	client expensesv1.ExpenseReportServiceClient
}

func (s relayOrderNoteIDExpenseReport) Deliver(ctx context.Context, rec relayOrderNoteIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetExpenseReport, &expensesv1.GetExpenseReportRequest{ExpenseReportId: rec.CorrelationID})
	return err
}
