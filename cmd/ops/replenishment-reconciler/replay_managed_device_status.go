package main

import (
	"context"
	"fmt"
	"log/slog"

	devicesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/devices/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayManagedDeviceStatus reads acme.devices.v1.ManagedDeviceService/GetManagedDevice and hands what it keeps to the sink of its kind.
func replayManagedDeviceStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := devicesv1.NewManagedDeviceServiceClient(conn)
	got, err := upstream.GetManagedDevice(ctx, &devicesv1.GetManagedDeviceRequest{ManagedDeviceId: "primary-replay-managed-device-status"})
	if err != nil {
		return fmt.Errorf("acme.devices.v1.ManagedDeviceService/GetManagedDevice: %w", err)
	}
	row := replayManagedDeviceStatusRecord{
		Status:  got.GetResult().GetStatus(),
		Message: got.GetResult().GetMessage(),
	}
	return deliverReplayManagedDeviceStatus(ctx, "carrier-rate-workflow", row, conn)
}

// replayManagedDeviceStatusSink is where replayManagedDeviceStatus hands each record.
type replayManagedDeviceStatusSink interface {
	Forward(ctx context.Context, rec replayManagedDeviceStatusRecord) error
}

// replayManagedDeviceStatusRecord is what replayManagedDeviceStatus keeps of each GetManagedDevice response.
type replayManagedDeviceStatusRecord struct {
	Status  string
	Message string
}

// replayManagedDeviceStatusReviewModerationCalculation writes records to acme.reviews.v1.ReviewModerationCalculationService.
type replayManagedDeviceStatusReviewModerationCalculation struct {
	client reviewsv1.ReviewModerationCalculationServiceClient
}

func (s replayManagedDeviceStatusReviewModerationCalculation) Forward(ctx context.Context, rec replayManagedDeviceStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateReviewModerations, &reviewsv1.RecalculateReviewModerationsRequest{ReviewModerationId: rec.Status})
	return err
}

// replayManagedDeviceStatusStockMovementApproval writes records to acme.inventory.v1.StockMovementApprovalService.
type replayManagedDeviceStatusStockMovementApproval struct {
	client inventoryv1.StockMovementApprovalServiceClient
}

func (s replayManagedDeviceStatusStockMovementApproval) Forward(ctx context.Context, rec replayManagedDeviceStatusRecord) error {
	_, err := s.client.GetStockMovementApprovalStatus(ctx, &inventoryv1.GetStockMovementApprovalStatusRequest{StockMovementId: rec.Message})
	return err
}

// replayManagedDeviceStatusCarrierRateWorkflow passes records to acme.shipping.v1.CarrierRateWorkflowService.
type replayManagedDeviceStatusCarrierRateWorkflow struct {
	client shippingv1.CarrierRateWorkflowServiceClient
}

func (s replayManagedDeviceStatusCarrierRateWorkflow) Forward(ctx context.Context, rec replayManagedDeviceStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalCarrierRateWorkflow, &shippingv1.SignalCarrierRateWorkflowRequest{CarrierRateId: rec.Message, Details: &shippingv1.SignalCarrierRateWorkflowRequest_Details{InitiatedBy: rec.Status}})
	return err
}

// replayManagedDeviceStatusLogOnly only logs, for kinds no service takes yet.
type replayManagedDeviceStatusLogOnly struct{}

func (replayManagedDeviceStatusLogOnly) Forward(ctx context.Context, rec replayManagedDeviceStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverReplayManagedDeviceStatus hands a record to the sink of its kind.
func deliverReplayManagedDeviceStatus(ctx context.Context, kind string, rec replayManagedDeviceStatusRecord, conn grpc.ClientConnInterface) error {
	var sink replayManagedDeviceStatusSink = replayManagedDeviceStatusLogOnly{}
	switch kind {
	case "review-moderation-calculation":
		sink = replayManagedDeviceStatusReviewModerationCalculation{client: reviewsv1.NewReviewModerationCalculationServiceClient(conn)}
	case "stock-movement-approval":
		sink = replayManagedDeviceStatusStockMovementApproval{client: inventoryv1.NewStockMovementApprovalServiceClient(conn)}
	case "carrier-rate-workflow":
		sink = replayManagedDeviceStatusCarrierRateWorkflow{client: shippingv1.NewCarrierRateWorkflowServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
