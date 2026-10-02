package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	ticketingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ticketing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryPartnerWebhookKind reads acme.partnerapi.v1.PartnerWebhookApprovalService/RejectPartnerWebhook and hands what it keeps to the sink of its kind.
func carryPartnerWebhookKind(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := partnerapiv1.NewPartnerWebhookApprovalServiceClient(conn)
	got, err := reader.RejectPartnerWebhook(ctx, &partnerapiv1.RejectPartnerWebhookRequest{PartnerWebhookId: "main-carry-partner-webhook-kind"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerWebhookApprovalService/RejectPartnerWebhook: %w", err)
	}
	row := carryPartnerWebhookKindRecord{
		Kind:             got.GetPartnerWebhook().GetKind(),
		Status:           got.GetOutcome().GetStatus(),
		PartnerWebhookID: got.GetPartnerWebhook().GetPartnerWebhookId(),
		Message:          text.Normalize(got.GetOutcome().GetMessage()),
	}
	return deliverCarryPartnerWebhookKind(ctx, "subscription-plan-approval", row, conn)
}

// carryPartnerWebhookKindDestination is where carryPartnerWebhookKind hands each record.
type carryPartnerWebhookKindDestination interface {
	Deliver(ctx context.Context, rec carryPartnerWebhookKindRecord) error
}

// carryPartnerWebhookKindRecord is what carryPartnerWebhookKind keeps of each RejectPartnerWebhook response.
type carryPartnerWebhookKindRecord struct {
	Kind             string
	Status           string
	PartnerWebhookID string
	Message          string
}

// carryPartnerWebhookKindWorkOrder passes records to acme.maintenance.v1.WorkOrderService.
type carryPartnerWebhookKindWorkOrder struct {
	client maintenancev1.WorkOrderServiceClient
}

func (s carryPartnerWebhookKindWorkOrder) Deliver(ctx context.Context, rec carryPartnerWebhookKindRecord) error {
	_, err := s.client.CreateWorkOrder(ctx, &maintenancev1.CreateWorkOrderRequest{WorkOrder: &maintenancev1.WorkOrder{Subject: rec.PartnerWebhookID}})
	return err
}

// carryPartnerWebhookKindProductVariantValidation writes records to acme.catalog.v1.ProductVariantValidationService.
type carryPartnerWebhookKindProductVariantValidation struct {
	client catalogv1.ProductVariantValidationServiceClient
}

func (s carryPartnerWebhookKindProductVariantValidation) Deliver(ctx context.Context, rec carryPartnerWebhookKindRecord) error {
	_, err := s.client.GetProductVariantRules(ctx, &catalogv1.GetProductVariantRulesRequest{ProductVariantId: rec.PartnerWebhookID})
	return err
}

// carryPartnerWebhookKindTicketQuery writes records to acme.ticketing.v1.TicketQueryService.
type carryPartnerWebhookKindTicketQuery struct {
	client ticketingv1.TicketQueryServiceClient
}

func (s carryPartnerWebhookKindTicketQuery) Deliver(ctx context.Context, rec carryPartnerWebhookKindRecord) error {
	_, err := s.client.CountTickets(ctx, &ticketingv1.CountTicketsRequest{OrderBy: rec.PartnerWebhookID, Filter: &ticketingv1.CountTicketsRequest_Filter{Query: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// carryPartnerWebhookKindSubscriptionPlanApproval writes records to acme.subscriptions.v1.SubscriptionPlanApprovalService.
type carryPartnerWebhookKindSubscriptionPlanApproval struct {
	client subscriptionsv1.SubscriptionPlanApprovalServiceClient
}

func (s carryPartnerWebhookKindSubscriptionPlanApproval) Deliver(ctx context.Context, rec carryPartnerWebhookKindRecord) error {
	_, err := s.client.ListPendingSubscriptionPlans(ctx, &subscriptionsv1.ListPendingSubscriptionPlansRequest{Filter: &subscriptionsv1.ListPendingSubscriptionPlansRequest_Filter{OwnerId: rec.Kind}})
	return err
}

// carryPartnerWebhookKindLogOnly only logs, for kinds no service takes yet.
type carryPartnerWebhookKindLogOnly struct{}

func (carryPartnerWebhookKindLogOnly) Deliver(ctx context.Context, rec carryPartnerWebhookKindRecord) error {
	slog.InfoContext(ctx, "no sink for record", "kind", rec.Kind)
	return nil
}

// deliverCarryPartnerWebhookKind hands a record to the sink of its kind.
func deliverCarryPartnerWebhookKind(ctx context.Context, kind string, rec carryPartnerWebhookKindRecord, conn grpc.ClientConnInterface) error {
	var sink carryPartnerWebhookKindDestination = carryPartnerWebhookKindLogOnly{}
	switch kind {
	case "work-order":
		sink = carryPartnerWebhookKindWorkOrder{client: maintenancev1.NewWorkOrderServiceClient(conn)}
	case "product-variant-validation":
		sink = carryPartnerWebhookKindProductVariantValidation{client: catalogv1.NewProductVariantValidationServiceClient(conn)}
	case "ticket-query":
		sink = carryPartnerWebhookKindTicketQuery{client: ticketingv1.NewTicketQueryServiceClient(conn)}
	case "subscription-plan-approval":
		sink = carryPartnerWebhookKindSubscriptionPlanApproval{client: subscriptionsv1.NewSubscriptionPlanApprovalServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
