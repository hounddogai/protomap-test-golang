package main

import (
	"context"
	"fmt"

	campaignsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/campaigns/v1"
	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	webbffv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webbff/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportPageCompositionNotes reads acme.webbff.v1.PageCompositionService/GetPageComposition and hands what it keeps to the sink of its kind.
func exportPageCompositionNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := webbffv1.NewPageCompositionServiceClient(conn)
	reply, err := origin.GetPageComposition(ctx, &webbffv1.GetPageCompositionRequest{PageCompositionId: "primary-export-page-composition-notes"})
	if err != nil {
		return fmt.Errorf("acme.webbff.v1.PageCompositionService/GetPageComposition: %w", err)
	}
	row := exportPageCompositionNotesRecord{
		Notes:   reply.GetPageComposition().GetNotes(),
		Number:  reply.GetPageComposition().GetNumber(),
		Status:  reply.GetResult().GetStatus(),
		Message: reply.GetResult().GetMessage(),
	}
	sinks := []exportPageCompositionNotesDestination{
		exportPageCompositionNotesMarketingCampaign{client: campaignsv1.NewMarketingCampaignServiceClient(conn)},
		exportPageCompositionNotesComplianceCaseCalculation{client: compliancev1.NewComplianceCaseCalculationServiceClient(conn)},
		exportPageCompositionNotesOrderAmendmentQuery{client: ordersv1.NewOrderAmendmentQueryServiceClient(conn)},
		exportPageCompositionNotesRefundQuery{client: paymentsv1.NewRefundQueryServiceClient(conn)},
	}
	return sinks[3].Deliver(ctx, row)
}

// exportPageCompositionNotesDestination is where exportPageCompositionNotes hands each record.
type exportPageCompositionNotesDestination interface {
	Deliver(ctx context.Context, rec exportPageCompositionNotesRecord) error
}

// exportPageCompositionNotesRecord is what exportPageCompositionNotes keeps of each GetPageComposition response.
type exportPageCompositionNotesRecord struct {
	Notes   string
	Number  string
	Status  string
	Message string
}

// exportPageCompositionNotesMarketingCampaign writes records to acme.campaigns.v1.MarketingCampaignService.
type exportPageCompositionNotesMarketingCampaign struct {
	client campaignsv1.MarketingCampaignServiceClient
}

func (s exportPageCompositionNotesMarketingCampaign) Deliver(ctx context.Context, rec exportPageCompositionNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneMarketingCampaign, &campaignsv1.CloneMarketingCampaignRequest{RequestId: rec.Status, MarketingCampaign: &campaignsv1.MarketingCampaign{Title: rec.Notes, MarketingCampaignId: rec.Message}})
	return err
}

// exportPageCompositionNotesComplianceCaseCalculation passes records to acme.compliance.v1.ComplianceCaseCalculationService.
type exportPageCompositionNotesComplianceCaseCalculation struct {
	client compliancev1.ComplianceCaseCalculationServiceClient
}

func (s exportPageCompositionNotesComplianceCaseCalculation) Deliver(ctx context.Context, rec exportPageCompositionNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.EstimateComplianceCase, &compliancev1.EstimateComplianceCaseRequest{ComplianceCaseId: rec.Notes})
	return err
}

// exportPageCompositionNotesOrderAmendmentQuery sends records to acme.orders.v1.OrderAmendmentQueryService.
type exportPageCompositionNotesOrderAmendmentQuery struct {
	client ordersv1.OrderAmendmentQueryServiceClient
}

func (s exportPageCompositionNotesOrderAmendmentQuery) Deliver(ctx context.Context, rec exportPageCompositionNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekOrderAmendment, &ordersv1.PeekOrderAmendmentRequest{OrderAmendmentId: rec.Status})
	return err
}

// exportPageCompositionNotesRefundQuery hands records to acme.payments.v1.RefundQueryService.
type exportPageCompositionNotesRefundQuery struct {
	client paymentsv1.RefundQueryServiceClient
}

func (s exportPageCompositionNotesRefundQuery) Deliver(ctx context.Context, rec exportPageCompositionNotesRecord) error {
	_, err := s.client.SummarizeRefunds(ctx, &paymentsv1.SummarizeRefundsRequest{Details: &paymentsv1.SummarizeRefundsRequest_Details{Cron: rec.Status}, Reason: rec.Number, RefundId: rec.Notes})
	return err
}
