package main

import (
	"context"
	"fmt"
	"log/slog"

	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"google.golang.org/grpc"
)

// settleReturnLabelWorkflowID reads acme.returns.v1.ReturnLabelWorkflowService/StartReturnLabelWorkflow and hands what it keeps to the sink of its kind.
func settleReturnLabelWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := returnsv1.NewReturnLabelWorkflowServiceClient(conn)
	reply, err := reader.StartReturnLabelWorkflow(ctx, &returnsv1.StartReturnLabelWorkflowRequest{ReturnLabelId: "nightly-settle-return-label-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.ReturnLabelWorkflowService/StartReturnLabelWorkflow: %w", err)
	}
	rec := settleReturnLabelWorkflowIDRecord{
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Message:     reply.GetResult().GetMessage(),
		Status:      reply.GetResult().GetStatus(),
		Number:      reply.GetReturnLabel().GetNumber(),
	}
	return deliverSettleReturnLabelWorkflowID(ctx, "search-query-query", rec, conn)
}

// settleReturnLabelWorkflowIDWriter is where settleReturnLabelWorkflowID hands each record.
type settleReturnLabelWorkflowIDWriter interface {
	Write(ctx context.Context, rec settleReturnLabelWorkflowIDRecord) error
}

// settleReturnLabelWorkflowIDRecord is what settleReturnLabelWorkflowID keeps of each StartReturnLabelWorkflow response.
type settleReturnLabelWorkflowIDRecord struct {
	ReferenceID string
	Message     string
	Status      string
	Number      string
}

// settleReturnLabelWorkflowIDRedemptionReporting writes records to acme.promotions.v1.RedemptionReportingService.
type settleReturnLabelWorkflowIDRedemptionReporting struct {
	client promotionsv1.RedemptionReportingServiceClient
}

func (s settleReturnLabelWorkflowIDRedemptionReporting) Write(ctx context.Context, rec settleReturnLabelWorkflowIDRecord) error {
	_, err := s.client.CountRedemptionTotals(ctx, &promotionsv1.CountRedemptionTotalsRequest{Filter: &promotionsv1.CountRedemptionTotalsRequest_Filter{Query: rec.Message, Region: rec.Number}, OrderBy: rec.ReferenceID})
	return err
}

// settleReturnLabelWorkflowIDSearchQueryQuery sends records to acme.search.v1.SearchQueryQueryService.
type settleReturnLabelWorkflowIDSearchQueryQuery struct {
	client searchv1.SearchQueryQueryServiceClient
}

func (s settleReturnLabelWorkflowIDSearchQueryQuery) Write(ctx context.Context, rec settleReturnLabelWorkflowIDRecord) error {
	_, err := s.client.PeekSearchQuery(ctx, &searchv1.PeekSearchQueryRequest{SearchQueryId: rec.Message})
	return err
}

// settleReturnLabelWorkflowIDPriceOverrideApproval passes records to acme.pricing.v1.PriceOverrideApprovalService.
type settleReturnLabelWorkflowIDPriceOverrideApproval struct {
	client pricingv1.PriceOverrideApprovalServiceClient
}

func (s settleReturnLabelWorkflowIDPriceOverrideApproval) Write(ctx context.Context, rec settleReturnLabelWorkflowIDRecord) error {
	_, err := s.client.RejectPriceOverride(ctx, &pricingv1.RejectPriceOverrideRequest{PriceOverride: &pricingv1.PriceOverride{PriceOverrideId: rec.Number}})
	return err
}

// settleReturnLabelWorkflowIDLogOnly only logs, for kinds no service takes yet.
type settleReturnLabelWorkflowIDLogOnly struct{}

func (settleReturnLabelWorkflowIDLogOnly) Write(ctx context.Context, rec settleReturnLabelWorkflowIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "referenceid", rec.ReferenceID)
	return nil
}

// deliverSettleReturnLabelWorkflowID hands a record to the sink of its kind.
func deliverSettleReturnLabelWorkflowID(ctx context.Context, kind string, rec settleReturnLabelWorkflowIDRecord, conn grpc.ClientConnInterface) error {
	var sink settleReturnLabelWorkflowIDWriter = settleReturnLabelWorkflowIDLogOnly{}
	switch kind {
	case "redemption-reporting":
		sink = settleReturnLabelWorkflowIDRedemptionReporting{client: promotionsv1.NewRedemptionReportingServiceClient(conn)}
	case "search-query-query":
		sink = settleReturnLabelWorkflowIDSearchQueryQuery{client: searchv1.NewSearchQueryQueryServiceClient(conn)}
	case "price-override-approval":
		sink = settleReturnLabelWorkflowIDPriceOverrideApproval{client: pricingv1.NewPriceOverrideApprovalServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
