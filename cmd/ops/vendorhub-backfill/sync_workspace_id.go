package main

import (
	"context"
	"fmt"

	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	timekeepingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/timekeeping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncWorkspaceID reads acme.datahub.v1.WorkspaceService/DeleteWorkspace and hands what it keeps to the sink of its kind.
func syncWorkspaceID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := datahubv1.NewWorkspaceServiceClient(conn)
	got, err := source.DeleteWorkspace(ctx, &datahubv1.DeleteWorkspaceRequest{Etag: "default-sync-workspace-id"})
	if err != nil {
		return fmt.Errorf("acme.datahub.v1.WorkspaceService/DeleteWorkspace: %w", err)
	}
	record := syncWorkspaceIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Message:       got.GetResult().GetMessage(),
		Status:        text.Normalize(got.GetResult().GetStatus()),
	}
	sinks := map[string]syncWorkspaceIDDestination{
		"timesheet":      syncWorkspaceIDTimesheet{client: timekeepingv1.NewTimesheetServiceClient(conn)},
		"order-workflow": syncWorkspaceIDOrderWorkflow{client: ordersv1.NewOrderWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "order-workflow" {
			continue
		}
		if err := sink.Write(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// syncWorkspaceIDDestination is where syncWorkspaceID hands each record.
type syncWorkspaceIDDestination interface {
	Write(ctx context.Context, rec syncWorkspaceIDRecord) error
}

// syncWorkspaceIDRecord is what syncWorkspaceID keeps of each DeleteWorkspace response.
type syncWorkspaceIDRecord struct {
	CorrelationID string
	Message       string
	Status        string
}

// syncWorkspaceIDTimesheet writes records to acme.timekeeping.v1.TimesheetService.
type syncWorkspaceIDTimesheet struct {
	client timekeepingv1.TimesheetServiceClient
}

func (s syncWorkspaceIDTimesheet) Write(ctx context.Context, rec syncWorkspaceIDRecord) error {
	_, err := s.client.CloneTimesheet(ctx, &timekeepingv1.CloneTimesheetRequest{RequestId: rec.CorrelationID, Timesheet: &timekeepingv1.Timesheet{Number: rec.Message, Notes: rec.Status}})
	return err
}

// syncWorkspaceIDOrderWorkflow writes records to acme.orders.v1.OrderWorkflowService.
type syncWorkspaceIDOrderWorkflow struct {
	client ordersv1.OrderWorkflowServiceClient
}

func (s syncWorkspaceIDOrderWorkflow) Write(ctx context.Context, rec syncWorkspaceIDRecord) error {
	_, err := s.client.StartOrderWorkflow(ctx, &ordersv1.StartOrderWorkflowRequest{Order: &ordersv1.Order{Number: rec.Message}})
	return err
}
