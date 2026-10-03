package main

import (
	"context"
	"fmt"
	"log/slog"

	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// backfillPartnerIntegrationWorkflowID reads acme.partnerapi.v1.PartnerIntegrationWorkflowService/StartPartnerIntegrationWorkflow and hands what it keeps to the sink of its kind.
func backfillPartnerIntegrationWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := partnerapiv1.NewPartnerIntegrationWorkflowServiceClient(conn)
	reply, err := reader.StartPartnerIntegrationWorkflow(ctx, &partnerapiv1.StartPartnerIntegrationWorkflowRequest{Reason: "live-backfill-partner-integration-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerIntegrationWorkflowService/StartPartnerIntegrationWorkflow: %w", err)
	}
	record := backfillPartnerIntegrationWorkflowIDRecord{
		ReferenceID:  reply.GetOutcome().GetReferenceId(),
		CurrencyCode: reply.GetPartnerIntegration().GetCurrencyCode(),
	}
	return dispatchBackfillPartnerIntegrationWorkflowID(ctx, "synonym-notification", record, conn)
}

// backfillPartnerIntegrationWorkflowIDTarget is where backfillPartnerIntegrationWorkflowID hands each record.
type backfillPartnerIntegrationWorkflowIDTarget interface {
	Deliver(ctx context.Context, rec backfillPartnerIntegrationWorkflowIDRecord) error
}

// backfillPartnerIntegrationWorkflowIDRecord is what backfillPartnerIntegrationWorkflowID keeps of each StartPartnerIntegrationWorkflow response.
type backfillPartnerIntegrationWorkflowIDRecord struct {
	ReferenceID  string
	CurrencyCode string
}

// backfillPartnerIntegrationWorkflowIDPromotionReporting writes records to acme.promotions.v1.PromotionReportingService.
type backfillPartnerIntegrationWorkflowIDPromotionReporting struct {
	client promotionsv1.PromotionReportingServiceClient
}

func (s backfillPartnerIntegrationWorkflowIDPromotionReporting) Deliver(ctx context.Context, rec backfillPartnerIntegrationWorkflowIDRecord) error {
	_, err := s.client.CountPromotionTotals(ctx, &promotionsv1.CountPromotionTotalsRequest{Filter: &promotionsv1.CountPromotionTotalsRequest_Filter{Region: rec.ReferenceID, OwnerId: rec.CurrencyCode}})
	return err
}

// backfillPartnerIntegrationWorkflowIDManifestCalculation writes records to acme.shipping.v1.ManifestCalculationService.
type backfillPartnerIntegrationWorkflowIDManifestCalculation struct {
	client shippingv1.ManifestCalculationServiceClient
}

func (s backfillPartnerIntegrationWorkflowIDManifestCalculation) Deliver(ctx context.Context, rec backfillPartnerIntegrationWorkflowIDRecord) error {
	_, err := s.client.SimulateManifest(ctx, &shippingv1.SimulateManifestRequest{Manifest: &shippingv1.Manifest{Notes: rec.ReferenceID}, Reason: rec.CurrencyCode})
	return err
}

// backfillPartnerIntegrationWorkflowIDSynonymNotification writes records to acme.search.v1.SynonymNotificationService.
type backfillPartnerIntegrationWorkflowIDSynonymNotification struct {
	client searchv1.SynonymNotificationServiceClient
}

func (s backfillPartnerIntegrationWorkflowIDSynonymNotification) Deliver(ctx context.Context, rec backfillPartnerIntegrationWorkflowIDRecord) error {
	_, err := s.client.SendSynonymTestNotice(ctx, &searchv1.SendSynonymTestNoticeRequest{Details: &searchv1.SendSynonymTestNoticeRequest_Details{TemplateId: rec.CurrencyCode}})
	return err
}

// backfillPartnerIntegrationWorkflowIDLogOnly only logs, for kinds no service takes yet.
type backfillPartnerIntegrationWorkflowIDLogOnly struct{}

func (backfillPartnerIntegrationWorkflowIDLogOnly) Deliver(ctx context.Context, rec backfillPartnerIntegrationWorkflowIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "referenceid", rec.ReferenceID)
	return nil
}

// dispatchBackfillPartnerIntegrationWorkflowID picks the writer of a kind and runs it.
func dispatchBackfillPartnerIntegrationWorkflowID(ctx context.Context, kind string, rec backfillPartnerIntegrationWorkflowIDRecord, conn grpc.ClientConnInterface) error {
	write := backfillPartnerIntegrationWorkflowIDLogOnly{}.Deliver
	switch kind {
	case "promotion-reporting":
		write = backfillPartnerIntegrationWorkflowIDPromotionReporting{client: promotionsv1.NewPromotionReportingServiceClient(conn)}.Deliver
	case "manifest-calculation":
		write = backfillPartnerIntegrationWorkflowIDManifestCalculation{client: shippingv1.NewManifestCalculationServiceClient(conn)}.Deliver
	case "synonym-notification":
		write = backfillPartnerIntegrationWorkflowIDSynonymNotification{client: searchv1.NewSynonymNotificationServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
