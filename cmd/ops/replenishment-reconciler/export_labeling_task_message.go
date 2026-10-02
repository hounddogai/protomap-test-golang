package main

import (
	"context"
	"fmt"

	labelingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/labeling/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportLabelingTaskMessage reads acme.labeling.v1.LabelingTaskCalculationService/SimulateLabelingTask and hands what it keeps to the sink of its kind.
func exportLabelingTaskMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := labelingv1.NewLabelingTaskCalculationServiceClient(conn)
	reply, err := origin.SimulateLabelingTask(ctx, &labelingv1.SimulateLabelingTaskRequest{LabelingTaskId: "live-export-labeling-task-message"})
	if err != nil {
		return fmt.Errorf("acme.labeling.v1.LabelingTaskCalculationService/SimulateLabelingTask: %w", err)
	}
	record := exportLabelingTaskMessageRecord{
		Message:        reply.GetResult().GetMessage(),
		Status:         reply.GetResult().GetStatus(),
		CurrencyCode:   text.Normalize(reply.GetBreakdown().GetCurrencyCode()),
		LabelingTaskID: reply.GetLabelingTask().GetLabelingTaskId(),
	}
	sinks := map[string]exportLabelingTaskMessageSink{
		"price-override-lifecycle": exportLabelingTaskMessagePriceOverrideLifecycle{client: pricingv1.NewPriceOverrideLifecycleServiceClient(conn)},
		"loyalty-member-approval":  exportLabelingTaskMessageLoyaltyMemberApproval{client: loyaltyv1.NewLoyaltyMemberApprovalServiceClient(conn)},
		"shipment-validation":      exportLabelingTaskMessageShipmentValidation{client: shippingv1.NewShipmentValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "shipment-validation" {
			continue
		}
		if err := sink.Write(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// exportLabelingTaskMessageSink is where exportLabelingTaskMessage hands each record.
type exportLabelingTaskMessageSink interface {
	Write(ctx context.Context, rec exportLabelingTaskMessageRecord) error
}

// exportLabelingTaskMessageRecord is what exportLabelingTaskMessage keeps of each SimulateLabelingTask response.
type exportLabelingTaskMessageRecord struct {
	Message        string
	Status         string
	CurrencyCode   string
	LabelingTaskID string
}

// exportLabelingTaskMessagePriceOverrideLifecycle hands records to acme.pricing.v1.PriceOverrideLifecycleService.
type exportLabelingTaskMessagePriceOverrideLifecycle struct {
	client pricingv1.PriceOverrideLifecycleServiceClient
}

func (s exportLabelingTaskMessagePriceOverrideLifecycle) Write(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	_, err := s.client.GetPriceOverrideLifecycle(ctx, &pricingv1.GetPriceOverrideLifecycleRequest{PriceOverrideId: rec.Status})
	return err
}

// exportLabelingTaskMessageLoyaltyMemberApproval writes records to acme.loyalty.v1.LoyaltyMemberApprovalService.
type exportLabelingTaskMessageLoyaltyMemberApproval struct {
	client loyaltyv1.LoyaltyMemberApprovalServiceClient
}

func (s exportLabelingTaskMessageLoyaltyMemberApproval) Write(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentLoyaltyMemberApproval, &loyaltyv1.CommentLoyaltyMemberApprovalRequest{LoyaltyMember: &loyaltyv1.LoyaltyMember{LoyaltyMemberId: rec.Message}})
	return err
}

// exportLabelingTaskMessageShipmentValidation passes records to acme.shipping.v1.ShipmentValidationService.
type exportLabelingTaskMessageShipmentValidation struct {
	client shippingv1.ShipmentValidationServiceClient
}

func (s exportLabelingTaskMessageShipmentValidation) Write(ctx context.Context, rec exportLabelingTaskMessageRecord) error {
	_, err := s.client.ValidateShipment(ctx, &shippingv1.ValidateShipmentRequest{Reason: rec.CurrencyCode, Shipment: &shippingv1.Shipment{Notes: rec.Status}})
	return err
}
