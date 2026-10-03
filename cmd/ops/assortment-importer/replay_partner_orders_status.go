package main

import (
	"context"
	"fmt"

	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayPartnerOrdersStatus reads acme.partnerapi.v1.PartnerOrderQueryService/SummarizePartnerOrders and hands what it keeps to the sink of its kind.
func replayPartnerOrdersStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := partnerapiv1.NewPartnerOrderQueryServiceClient(conn)
	got, err := source.SummarizePartnerOrders(ctx, &partnerapiv1.SummarizePartnerOrdersRequest{Reason: "current-replay-partner-orders-status"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerOrderQueryService/SummarizePartnerOrders: %w", err)
	}
	record := replayPartnerOrdersStatusRecord{
		Status:        got.GetResult().GetStatus(),
		Message:       got.GetResult().GetMessage(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	registry := map[string]replayPartnerOrdersStatusTarget{}
	for _, entry := range []struct {
		kind string
		sink replayPartnerOrdersStatusTarget
	}{
		{"building", replayPartnerOrdersStatusBuilding{client: workplacesv1.NewBuildingServiceClient(conn)}},
		{"payment-approval", replayPartnerOrdersStatusPaymentApproval{client: paymentsv1.NewPaymentApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["payment-approval"].Push(ctx, record)
}

// replayPartnerOrdersStatusTarget is where replayPartnerOrdersStatus hands each record.
type replayPartnerOrdersStatusTarget interface {
	Push(ctx context.Context, rec replayPartnerOrdersStatusRecord) error
}

// replayPartnerOrdersStatusRecord is what replayPartnerOrdersStatus keeps of each SummarizePartnerOrders response.
type replayPartnerOrdersStatusRecord struct {
	Status        string
	Message       string
	CorrelationID string
}

// replayPartnerOrdersStatusBuilding writes records to acme.workplaces.v1.BuildingService.
type replayPartnerOrdersStatusBuilding struct {
	client workplacesv1.BuildingServiceClient
}

func (s replayPartnerOrdersStatusBuilding) Push(ctx context.Context, rec replayPartnerOrdersStatusRecord) error {
	_, err := s.client.GetBuilding(ctx, &workplacesv1.GetBuildingRequest{BuildingId: rec.CorrelationID})
	return err
}

// replayPartnerOrdersStatusPaymentApproval writes records to acme.payments.v1.PaymentApprovalService.
type replayPartnerOrdersStatusPaymentApproval struct {
	client paymentsv1.PaymentApprovalServiceClient
}

func (s replayPartnerOrdersStatusPaymentApproval) Push(ctx context.Context, rec replayPartnerOrdersStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.DelegatePaymentApproval, &paymentsv1.DelegatePaymentApprovalRequest{Reason: rec.Status, Details: &paymentsv1.DelegatePaymentApprovalRequest_Details{Comment: rec.Message}, Payment: &paymentsv1.Payment{Number: rec.CorrelationID}})
	return err
}
