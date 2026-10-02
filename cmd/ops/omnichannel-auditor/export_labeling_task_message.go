package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	devicesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/devices/v1"
	labelingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/labeling/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportLabelingTaskMessage reads acme.labeling.v1.LabelingTaskService/UpdateLabelingTask and hands what it keeps to the sink of its kind.
func exportLabelingTaskMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := labelingv1.NewLabelingTaskServiceClient(conn)
	got, err := origin.UpdateLabelingTask(ctx, &labelingv1.UpdateLabelingTaskRequest{})
	if err != nil {
		return fmt.Errorf("acme.labeling.v1.LabelingTaskService/UpdateLabelingTask: %w", err)
	}
	entry := exportLabelingTaskMessageRecord{
		Message:        got.GetResult().GetMessage(),
		LabelingTaskID: got.GetLabelingTask().GetLabelingTaskId(),
	}
	return dispatchExportLabelingTaskMessage(ctx, "managed-device-query", entry, conn)
}

// exportLabelingTaskMessageWriter is where exportLabelingTaskMessage hands each record.
type exportLabelingTaskMessageWriter interface {
	Send(ctx context.Context, rec exportLabelingTaskMessageRecord) error
}

// exportLabelingTaskMessageRecord is what exportLabelingTaskMessage keeps of each UpdateLabelingTask response.
type exportLabelingTaskMessageRecord struct {
	Message        string
	LabelingTaskID string
}

// exportLabelingTaskMessageCustomerSegmentCalculation sends records to acme.customers.v1.CustomerSegmentCalculationService.
type exportLabelingTaskMessageCustomerSegmentCalculation struct {
	client customersv1.CustomerSegmentCalculationServiceClient
}

func (s exportLabelingTaskMessageCustomerSegmentCalculation) Send(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateCustomerSegments, &customersv1.RecalculateCustomerSegmentsRequest{Reason: rec.LabelingTaskID})
	return err
}

// exportLabelingTaskMessageShipment writes records to acme.shipping.v1.ShipmentService.
type exportLabelingTaskMessageShipment struct {
	client shippingv1.ShipmentServiceClient
}

func (s exportLabelingTaskMessageShipment) Send(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	_, err := s.client.GetShipment(ctx, &shippingv1.GetShipmentRequest{ShipmentId: rec.LabelingTaskID})
	return err
}

// exportLabelingTaskMessageManagedDeviceQuery sends records to acme.devices.v1.ManagedDeviceQueryService.
type exportLabelingTaskMessageManagedDeviceQuery struct {
	client devicesv1.ManagedDeviceQueryServiceClient
}

func (s exportLabelingTaskMessageManagedDeviceQuery) Send(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	_, err := s.client.CountManagedDevices(ctx, &devicesv1.CountManagedDevicesRequest{OrderBy: rec.Message})
	return err
}

// exportLabelingTaskMessageLogOnly only logs, for kinds no service takes yet.
type exportLabelingTaskMessageLogOnly struct{}

func (exportLabelingTaskMessageLogOnly) Send(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchExportLabelingTaskMessage picks the writer of a kind and runs it.
func dispatchExportLabelingTaskMessage(ctx context.Context, kind string, rec exportLabelingTaskMessageRecord, conn grpc.ClientConnInterface) error {
	write := exportLabelingTaskMessageLogOnly{}.Send
	switch kind {
	case "customer-segment-calculation":
		write = exportLabelingTaskMessageCustomerSegmentCalculation{client: customersv1.NewCustomerSegmentCalculationServiceClient(conn)}.Send
	case "shipment":
		write = exportLabelingTaskMessageShipment{client: shippingv1.NewShipmentServiceClient(conn)}.Send
	case "managed-device-query":
		write = exportLabelingTaskMessageManagedDeviceQuery{client: devicesv1.NewManagedDeviceQueryServiceClient(conn)}.Send
	}
	return write(ctx, rec)
}
