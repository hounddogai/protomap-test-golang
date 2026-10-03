package main

import (
	"context"
	"fmt"

	careplansv1 "github.com/hounddogai/protomap-test-golang/gen/acme/careplans/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// pushCarePlanMessage reads acme.careplans.v1.CarePlanCalculationService/QuoteCarePlan and hands what it keeps to the sink of its kind.
func pushCarePlanMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := careplansv1.NewCarePlanCalculationServiceClient(conn)
	resp, err := reader.QuoteCarePlan(ctx, &careplansv1.QuoteCarePlanRequest{Reason: "current-push-care-plan-message"})
	if err != nil {
		return fmt.Errorf("acme.careplans.v1.CarePlanCalculationService/QuoteCarePlan: %w", err)
	}
	record := pushCarePlanMessageRecord{
		Message: resp.GetResult().GetMessage(),
		Status:  resp.GetResult().GetStatus(),
		Number:  text.Normalize(resp.GetCarePlan().GetNumber()),
	}
	sinks := map[string]pushCarePlanMessageSink{
		"partner-order":     pushCarePlanMessagePartnerOrder{client: partnerapiv1.NewPartnerOrderServiceClient(conn)},
		"customer-approval": pushCarePlanMessageCustomerApproval{client: customersv1.NewCustomerApprovalServiceClient(conn)},
	}
	return routePushCarePlanMessage(ctx, "partner-order", record, sinks)
}

// pushCarePlanMessageSink is where pushCarePlanMessage hands each record.
type pushCarePlanMessageSink interface {
	Apply(ctx context.Context, rec pushCarePlanMessageRecord) error
}

// pushCarePlanMessageRecord is what pushCarePlanMessage keeps of each QuoteCarePlan response.
type pushCarePlanMessageRecord struct {
	Message string
	Status  string
	Number  string
}

// pushCarePlanMessagePartnerOrder hands records to acme.partnerapi.v1.PartnerOrderService.
type pushCarePlanMessagePartnerOrder struct {
	client partnerapiv1.PartnerOrderServiceClient
}

func (s pushCarePlanMessagePartnerOrder) Apply(ctx context.Context, rec pushCarePlanMessageRecord) error {
	_, err := s.client.UpdatePartnerOrder(ctx, &partnerapiv1.UpdatePartnerOrderRequest{PartnerOrder: &partnerapiv1.PartnerOrder{Number: rec.Status}})
	return err
}

// pushCarePlanMessageCustomerApproval passes records to acme.customers.v1.CustomerApprovalService.
type pushCarePlanMessageCustomerApproval struct {
	client customersv1.CustomerApprovalServiceClient
}

func (s pushCarePlanMessageCustomerApproval) Apply(ctx context.Context, rec pushCarePlanMessageRecord) error {
	_, err := s.client.GetCustomerApprovalStatus(ctx, &customersv1.GetCustomerApprovalStatusRequest{CustomerId: rec.Status})
	return err
}

// routePushCarePlanMessage hands a record to the sink registered for kind.
func routePushCarePlanMessage(ctx context.Context, kind string, rec pushCarePlanMessageRecord, sinks map[string]pushCarePlanMessageSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Apply(ctx, rec)
}
