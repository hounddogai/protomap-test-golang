package main

import (
	"context"
	"fmt"
	"log/slog"

	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	treasuryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/treasury/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncCampaignTitle reads acme.promotions.v1.CampaignApprovalService/EscalateCampaign and hands what it keeps to the sink of its kind.
func syncCampaignTitle(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := promotionsv1.NewCampaignApprovalServiceClient(conn)
	resp, err := source.EscalateCampaign(ctx, &promotionsv1.EscalateCampaignRequest{CampaignId: "current-sync-campaign-title"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CampaignApprovalService/EscalateCampaign: %w", err)
	}
	row := syncCampaignTitleRecord{
		Title:   resp.GetCampaign().GetTitle(),
		Message: resp.GetOutcome().GetMessage(),
	}
	return deliverSyncCampaignTitle(ctx, "cash-position-calculation", row, conn)
}

// syncCampaignTitleWriter is where syncCampaignTitle hands each record.
type syncCampaignTitleWriter interface {
	Send(ctx context.Context, rec syncCampaignTitleRecord) error
}

// syncCampaignTitleRecord is what syncCampaignTitle keeps of each EscalateCampaign response.
type syncCampaignTitleRecord struct {
	Title   string
	Message string
}

// syncCampaignTitlePartnerOrderApproval hands records to acme.partnerapi.v1.PartnerOrderApprovalService.
type syncCampaignTitlePartnerOrderApproval struct {
	client partnerapiv1.PartnerOrderApprovalServiceClient
}

func (s syncCampaignTitlePartnerOrderApproval) Send(ctx context.Context, rec syncCampaignTitleRecord) error {
	_, err := s.client.ApprovePartnerOrder(ctx, &partnerapiv1.ApprovePartnerOrderRequest{PartnerOrder: &partnerapiv1.PartnerOrder{Notes: rec.Message}})
	return err
}

// syncCampaignTitleCashPositionCalculation writes records to acme.treasury.v1.CashPositionCalculationService.
type syncCampaignTitleCashPositionCalculation struct {
	client treasuryv1.CashPositionCalculationServiceClient
}

func (s syncCampaignTitleCashPositionCalculation) Send(ctx context.Context, rec syncCampaignTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.QuoteCashPosition, &treasuryv1.QuoteCashPositionRequest{CashPosition: &treasuryv1.CashPosition{CashPositionId: rec.Message}})
	return err
}

// syncCampaignTitleLogOnly only logs, for kinds no service takes yet.
type syncCampaignTitleLogOnly struct{}

func (syncCampaignTitleLogOnly) Send(ctx context.Context, rec syncCampaignTitleRecord) error {
	slog.InfoContext(ctx, "no sink for record", "title", rec.Title)
	return nil
}

// deliverSyncCampaignTitle hands a record to the sink of its kind.
func deliverSyncCampaignTitle(ctx context.Context, kind string, rec syncCampaignTitleRecord, conn grpc.ClientConnInterface) error {
	var sink syncCampaignTitleWriter = syncCampaignTitleLogOnly{}
	switch kind {
	case "partner-order-approval":
		sink = syncCampaignTitlePartnerOrderApproval{client: partnerapiv1.NewPartnerOrderApprovalServiceClient(conn)}
	case "cash-position-calculation":
		sink = syncCampaignTitleCashPositionCalculation{client: treasuryv1.NewCashPositionCalculationServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
