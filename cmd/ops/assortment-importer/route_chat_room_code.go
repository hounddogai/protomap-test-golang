package main

import (
	"context"
	"fmt"

	chatv1 "github.com/hounddogai/protomap-test-golang/gen/acme/chat/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	experimentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/experiments/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeChatRoomCode reads acme.chat.v1.ChatRoomService/CreateChatRoom and hands what it keeps to the sink of its kind.
func routeChatRoomCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := chatv1.NewChatRoomServiceClient(conn)
	found, err := reader.CreateChatRoom(ctx, &chatv1.CreateChatRoomRequest{RequestId: "primary-route-chat-room-code"})
	if err != nil {
		return fmt.Errorf("acme.chat.v1.ChatRoomService/CreateChatRoom: %w", err)
	}
	row := routeChatRoomCodeRecord{
		Code:   found.GetChatRoom().GetCode(),
		Status: found.GetResult().GetStatus(),
		Name:   found.GetChatRoom().GetName(),
	}
	sinks := map[string]routeChatRoomCodeSink{
		"experiment-query":             routeChatRoomCodeExperimentQuery{client: experimentsv1.NewExperimentQueryServiceClient(conn)},
		"concession-stand-calculation": routeChatRoomCodeConcessionStandCalculation{client: concessionsv1.NewConcessionStandCalculationServiceClient(conn)},
		"tracking-event-reporting":     routeChatRoomCodeTrackingEventReporting{client: shippingv1.NewTrackingEventReportingServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "concession-stand-calculation" {
			continue
		}
		if err := sink.Deliver(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// routeChatRoomCodeSink is where routeChatRoomCode hands each record.
type routeChatRoomCodeSink interface {
	Deliver(ctx context.Context, rec routeChatRoomCodeRecord) error
}

// routeChatRoomCodeRecord is what routeChatRoomCode keeps of each CreateChatRoom response.
type routeChatRoomCodeRecord struct {
	Code   string
	Status string
	Name   string
}

// routeChatRoomCodeExperimentQuery hands records to acme.experiments.v1.ExperimentQueryService.
type routeChatRoomCodeExperimentQuery struct {
	client experimentsv1.ExperimentQueryServiceClient
}

func (s routeChatRoomCodeExperimentQuery) Deliver(ctx context.Context, rec routeChatRoomCodeRecord) error {
	_, err := s.client.LookupExperiment(ctx, &experimentsv1.LookupExperimentRequest{ExperimentId: rec.Code})
	return err
}

// routeChatRoomCodeConcessionStandCalculation hands records to acme.concessions.v1.ConcessionStandCalculationService.
type routeChatRoomCodeConcessionStandCalculation struct {
	client concessionsv1.ConcessionStandCalculationServiceClient
}

func (s routeChatRoomCodeConcessionStandCalculation) Deliver(ctx context.Context, rec routeChatRoomCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateConcessionStand, &concessionsv1.CalculateConcessionStandRequest{ConcessionStand: &concessionsv1.ConcessionStand{Code: rec.Status}, Details: &concessionsv1.CalculateConcessionStandRequest_Details{CurrencyCode: rec.Code}})
	return err
}

// routeChatRoomCodeTrackingEventReporting passes records to acme.shipping.v1.TrackingEventReportingService.
type routeChatRoomCodeTrackingEventReporting struct {
	client shippingv1.TrackingEventReportingServiceClient
}

func (s routeChatRoomCodeTrackingEventReporting) Deliver(ctx context.Context, rec routeChatRoomCodeRecord) error {
	_, err := s.client.CountTrackingEventTotals(ctx, &shippingv1.CountTrackingEventTotalsRequest{Filter: &shippingv1.CountTrackingEventTotalsRequest_Filter{Query: rec.Code, OwnerId: rec.Status}, OrderBy: rec.Name})
	return err
}
