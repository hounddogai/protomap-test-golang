package main

import (
	"context"
	"fmt"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	performersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/performers/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayPerformersID reads acme.performers.v1.PerformerService/ListPerformers and hands what it keeps to the sink of its kind.
func replayPerformersID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := performersv1.NewPerformerServiceClient(conn)
	got, err := reader.ListPerformers(ctx, &performersv1.ListPerformersRequest{OrderBy: "main-replay-performers-id"})
	if err != nil {
		return fmt.Errorf("acme.performers.v1.PerformerService/ListPerformers: %w", err)
	}
	record := replayPerformersIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
	}
	registry := map[string]replayPerformersIDSink{}
	for _, entry := range []struct {
		kind string
		sink replayPerformersIDSink
	}{
		{"order-note-reporting", replayPerformersIDOrderNoteReporting{client: ordersv1.NewOrderNoteReportingServiceClient(conn)}},
		{"return-label-lifecycle", replayPerformersIDReturnLabelLifecycle{client: returnsv1.NewReturnLabelLifecycleServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["order-note-reporting"].Forward(ctx, record)
}

// replayPerformersIDSink is where replayPerformersID hands each record.
type replayPerformersIDSink interface {
	Forward(ctx context.Context, rec replayPerformersIDRecord) error
}

// replayPerformersIDRecord is what replayPerformersID keeps of each ListPerformers response.
type replayPerformersIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// replayPerformersIDOrderNoteReporting passes records to acme.orders.v1.OrderNoteReportingService.
type replayPerformersIDOrderNoteReporting struct {
	client ordersv1.OrderNoteReportingServiceClient
}

func (s replayPerformersIDOrderNoteReporting) Forward(ctx context.Context, rec replayPerformersIDRecord) error {
	_, err := s.client.ListOrderNoteReports(ctx, &ordersv1.ListOrderNoteReportsRequest{Filter: &ordersv1.ListOrderNoteReportsRequest_Filter{Region: rec.Message}})
	return err
}

// replayPerformersIDReturnLabelLifecycle passes records to acme.returns.v1.ReturnLabelLifecycleService.
type replayPerformersIDReturnLabelLifecycle struct {
	client returnsv1.ReturnLabelLifecycleServiceClient
}

func (s replayPerformersIDReturnLabelLifecycle) Forward(ctx context.Context, rec replayPerformersIDRecord) error {
	_, err := s.client.RenewReturnLabel(ctx, &returnsv1.RenewReturnLabelRequest{Details: &returnsv1.RenewReturnLabelRequest_Details{ReasonCode: rec.Status}, ReturnLabelId: rec.CorrelationID, Reason: rec.Message})
	return err
}
