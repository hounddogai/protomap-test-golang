package main

import (
	"context"
	"fmt"
	"log/slog"

	chatv1 "github.com/hounddogai/protomap-test-golang/gen/acme/chat/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillShipmentWorkflowID reads acme.shipping.v1.ShipmentWorkflowService/AdvanceShipmentWorkflow and hands what it keeps to the sink of its kind.
func backfillShipmentWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := shippingv1.NewShipmentWorkflowServiceClient(conn)
	got, err := source.AdvanceShipmentWorkflow(ctx, &shippingv1.AdvanceShipmentWorkflowRequest{Reason: "nightly-backfill-shipment-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ShipmentWorkflowService/AdvanceShipmentWorkflow: %w", err)
	}
	record := backfillShipmentWorkflowIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Number:        got.GetShipment().GetNumber(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		ReferenceID:   text.Normalize(got.GetOutcome().GetReferenceId()),
	}
	return dispatchBackfillShipmentWorkflowID(ctx, "packing-slip-query", record, conn)
}

// backfillShipmentWorkflowIDTarget is where backfillShipmentWorkflowID hands each record.
type backfillShipmentWorkflowIDTarget interface {
	Write(ctx context.Context, rec backfillShipmentWorkflowIDRecord) error
}

// backfillShipmentWorkflowIDRecord is what backfillShipmentWorkflowID keeps of each AdvanceShipmentWorkflow response.
type backfillShipmentWorkflowIDRecord struct {
	CorrelationID string
	Number        string
	Message       string
	ReferenceID   string
}

// backfillShipmentWorkflowIDPackingSlipQuery hands records to acme.fulfillment.v1.PackingSlipQueryService.
type backfillShipmentWorkflowIDPackingSlipQuery struct {
	client fulfillmentv1.PackingSlipQueryServiceClient
}

func (s backfillShipmentWorkflowIDPackingSlipQuery) Write(ctx context.Context, rec backfillShipmentWorkflowIDRecord) error {
	_, err := s.client.FindPackingSlips(ctx, &fulfillmentv1.FindPackingSlipsRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}, Filter: &fulfillmentv1.FindPackingSlipsRequest_Filter{Query: rec.Message, OwnerId: rec.ReferenceID}})
	return err
}

// backfillShipmentWorkflowIDShipmentQuery passes records to acme.shipping.v1.ShipmentQueryService.
type backfillShipmentWorkflowIDShipmentQuery struct {
	client shippingv1.ShipmentQueryServiceClient
}

func (s backfillShipmentWorkflowIDShipmentQuery) Write(ctx context.Context, rec backfillShipmentWorkflowIDRecord) error {
	_, err := s.client.SummarizeShipments(ctx, &shippingv1.SummarizeShipmentsRequest{Reason: rec.ReferenceID, Details: &shippingv1.SummarizeShipmentsRequest_Details{Cron: rec.Message, Format: rec.CorrelationID}})
	return err
}

// backfillShipmentWorkflowIDChatRoomQuery writes records to acme.chat.v1.ChatRoomQueryService.
type backfillShipmentWorkflowIDChatRoomQuery struct {
	client chatv1.ChatRoomQueryServiceClient
}

func (s backfillShipmentWorkflowIDChatRoomQuery) Write(ctx context.Context, rec backfillShipmentWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizeChatRooms, &chatv1.SummarizeChatRoomsRequest{ChatRoomId: rec.ReferenceID, Details: &chatv1.SummarizeChatRoomsRequest_Details{Format: rec.Number, Cron: rec.CorrelationID}})
	return err
}

// backfillShipmentWorkflowIDPreferenceCalculation passes records to acme.customers.v1.PreferenceCalculationService.
type backfillShipmentWorkflowIDPreferenceCalculation struct {
	client customersv1.PreferenceCalculationServiceClient
}

func (s backfillShipmentWorkflowIDPreferenceCalculation) Write(ctx context.Context, rec backfillShipmentWorkflowIDRecord) error {
	_, err := s.client.CalculatePreference(ctx, &customersv1.CalculatePreferenceRequest{Reason: rec.ReferenceID, PreferenceId: rec.Number, Preference: &customersv1.Preference{PreferenceId: rec.CorrelationID}})
	return err
}

// backfillShipmentWorkflowIDLogOnly only logs, for kinds no service takes yet.
type backfillShipmentWorkflowIDLogOnly struct{}

func (backfillShipmentWorkflowIDLogOnly) Write(ctx context.Context, rec backfillShipmentWorkflowIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchBackfillShipmentWorkflowID picks the writer of a kind and runs it.
func dispatchBackfillShipmentWorkflowID(ctx context.Context, kind string, rec backfillShipmentWorkflowIDRecord, conn grpc.ClientConnInterface) error {
	write := backfillShipmentWorkflowIDLogOnly{}.Write
	switch kind {
	case "packing-slip-query":
		write = backfillShipmentWorkflowIDPackingSlipQuery{client: fulfillmentv1.NewPackingSlipQueryServiceClient(conn)}.Write
	case "shipment-query":
		write = backfillShipmentWorkflowIDShipmentQuery{client: shippingv1.NewShipmentQueryServiceClient(conn)}.Write
	case "chat-room-query":
		write = backfillShipmentWorkflowIDChatRoomQuery{client: chatv1.NewChatRoomQueryServiceClient(conn)}.Write
	case "preference-calculation":
		write = backfillShipmentWorkflowIDPreferenceCalculation{client: customersv1.NewPreferenceCalculationServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
