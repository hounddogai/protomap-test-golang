package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	itsmv1 "github.com/hounddogai/protomap-test-golang/gen/acme/itsm/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorIncidentsMessage reads acme.itsm.v1.IncidentCalculationService/RecalculateIncidents and hands what it keeps to the sink of its kind.
func mirrorIncidentsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := itsmv1.NewIncidentCalculationServiceClient(conn)
	found, err := upstream.RecalculateIncidents(ctx, &itsmv1.RecalculateIncidentsRequest{Reason: "main-mirror-incidents-message"})
	if err != nil {
		return fmt.Errorf("acme.itsm.v1.IncidentCalculationService/RecalculateIncidents: %w", err)
	}
	row := mirrorIncidentsMessageRecord{
		Message:      found.GetResult().GetMessage(),
		Status:       found.GetResult().GetStatus(),
		Subject:      found.GetIncident().GetSubject(),
		CurrencyCode: found.GetBreakdown().GetCurrencyCode(),
	}
	sinks := []mirrorIncidentsMessageSink{
		mirrorIncidentsMessageTenantNotification{client: identityv1.NewTenantNotificationServiceClient(conn)},
		mirrorIncidentsMessageWorkOrder{client: maintenancev1.NewWorkOrderServiceClient(conn)},
		mirrorIncidentsMessageSupplierQuery{client: suppliersv1.NewSupplierQueryServiceClient(conn)},
		mirrorIncidentsMessageGiftCardBatchQuery{client: giftcardsv1.NewGiftCardBatchQueryServiceClient(conn)},
	}
	return sinks[1].Apply(ctx, row)
}

// mirrorIncidentsMessageSink is where mirrorIncidentsMessage hands each record.
type mirrorIncidentsMessageSink interface {
	Apply(ctx context.Context, rec mirrorIncidentsMessageRecord) error
}

// mirrorIncidentsMessageRecord is what mirrorIncidentsMessage keeps of each RecalculateIncidents response.
type mirrorIncidentsMessageRecord struct {
	Message      string
	Status       string
	Subject      string
	CurrencyCode string
}

// mirrorIncidentsMessageTenantNotification sends records to acme.identity.v1.TenantNotificationService.
type mirrorIncidentsMessageTenantNotification struct {
	client identityv1.TenantNotificationServiceClient
}

func (s mirrorIncidentsMessageTenantNotification) Apply(ctx context.Context, rec mirrorIncidentsMessageRecord) error {
	_, err := s.client.SendTenantTestNotice(ctx, &identityv1.SendTenantTestNoticeRequest{Reason: rec.Message, Details: &identityv1.SendTenantTestNoticeRequest_Details{TemplateId: rec.Status}, TenantId: rec.CurrencyCode})
	return err
}

// mirrorIncidentsMessageWorkOrder sends records to acme.maintenance.v1.WorkOrderService.
type mirrorIncidentsMessageWorkOrder struct {
	client maintenancev1.WorkOrderServiceClient
}

func (s mirrorIncidentsMessageWorkOrder) Apply(ctx context.Context, rec mirrorIncidentsMessageRecord) error {
	_, err := s.client.GetWorkOrder(ctx, &maintenancev1.GetWorkOrderRequest{WorkOrderId: rec.Status})
	return err
}

// mirrorIncidentsMessageSupplierQuery sends records to acme.suppliers.v1.SupplierQueryService.
type mirrorIncidentsMessageSupplierQuery struct {
	client suppliersv1.SupplierQueryServiceClient
}

func (s mirrorIncidentsMessageSupplierQuery) Apply(ctx context.Context, rec mirrorIncidentsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekSupplier, &suppliersv1.PeekSupplierRequest{SupplierId: rec.Status})
	return err
}

// mirrorIncidentsMessageGiftCardBatchQuery sends records to acme.giftcards.v1.GiftCardBatchQueryService.
type mirrorIncidentsMessageGiftCardBatchQuery struct {
	client giftcardsv1.GiftCardBatchQueryServiceClient
}

func (s mirrorIncidentsMessageGiftCardBatchQuery) Apply(ctx context.Context, rec mirrorIncidentsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizeGiftCardBatches, &giftcardsv1.SummarizeGiftCardBatchesRequest{GiftCardBatchId: rec.Subject, Details: &giftcardsv1.SummarizeGiftCardBatchesRequest_Details{Cron: rec.Status}})
	return err
}
