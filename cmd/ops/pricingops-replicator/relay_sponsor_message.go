package main

import (
	"context"
	"fmt"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	procurementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/procurement/v1"
	sponsorshipsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sponsorships/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"google.golang.org/grpc"
)

// relaySponsorMessage reads acme.sponsorships.v1.SponsorService/DeleteSponsor and hands what it keeps to the sink of its kind.
func relaySponsorMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := sponsorshipsv1.NewSponsorServiceClient(conn)
	found, err := reader.DeleteSponsor(ctx, &sponsorshipsv1.DeleteSponsorRequest{SponsorId: "live-relay-sponsor-message"})
	if err != nil {
		return fmt.Errorf("acme.sponsorships.v1.SponsorService/DeleteSponsor: %w", err)
	}
	rec := relaySponsorMessageRecord{
		Message: found.GetResult().GetMessage(),
		Status:  found.GetResult().GetStatus(),
	}
	for _, sink := range []relaySponsorMessageTarget{
		relaySponsorMessageRenewalScheduleWorkflow{client: subscriptionsv1.NewRenewalScheduleWorkflowServiceClient(conn)},
		relaySponsorMessageOrderLifecycle{client: ordersv1.NewOrderLifecycleServiceClient(conn)},
		relaySponsorMessagePurchaseRequisition{client: procurementv1.NewPurchaseRequisitionServiceClient(conn)},
	} {
		if err := sink.Deliver(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// relaySponsorMessageTarget is where relaySponsorMessage hands each record.
type relaySponsorMessageTarget interface {
	Deliver(ctx context.Context, rec relaySponsorMessageRecord) error
}

// relaySponsorMessageRecord is what relaySponsorMessage keeps of each DeleteSponsor response.
type relaySponsorMessageRecord struct {
	Message string
	Status  string
}

// relaySponsorMessageRenewalScheduleWorkflow writes records to acme.subscriptions.v1.RenewalScheduleWorkflowService.
type relaySponsorMessageRenewalScheduleWorkflow struct {
	client subscriptionsv1.RenewalScheduleWorkflowServiceClient
}

func (s relaySponsorMessageRenewalScheduleWorkflow) Deliver(ctx context.Context, rec relaySponsorMessageRecord) error {
	_, err := s.client.AdvanceRenewalScheduleWorkflow(ctx, &subscriptionsv1.AdvanceRenewalScheduleWorkflowRequest{RenewalSchedule: &subscriptionsv1.RenewalSchedule{Title: rec.Message}})
	return err
}

// relaySponsorMessageOrderLifecycle writes records to acme.orders.v1.OrderLifecycleService.
type relaySponsorMessageOrderLifecycle struct {
	client ordersv1.OrderLifecycleServiceClient
}

func (s relaySponsorMessageOrderLifecycle) Deliver(ctx context.Context, rec relaySponsorMessageRecord) error {
	_, err := s.client.ReinstateOrder(ctx, &ordersv1.ReinstateOrderRequest{Details: &ordersv1.ReinstateOrderRequest_Details{ReasonCode: rec.Status}})
	return err
}

// relaySponsorMessagePurchaseRequisition writes records to acme.procurement.v1.PurchaseRequisitionService.
type relaySponsorMessagePurchaseRequisition struct {
	client procurementv1.PurchaseRequisitionServiceClient
}

func (s relaySponsorMessagePurchaseRequisition) Deliver(ctx context.Context, rec relaySponsorMessageRecord) error {
	_, err := s.client.GetPurchaseRequisition(ctx, &procurementv1.GetPurchaseRequisitionRequest{PurchaseRequisitionId: rec.Status})
	return err
}
