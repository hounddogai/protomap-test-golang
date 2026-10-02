package main

import (
	"context"
	"fmt"
	"log/slog"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// pushPriceQuoteApprovalStatusStatus reads acme.pricing.v1.PriceQuoteApprovalService/GetPriceQuoteApprovalStatus and hands what it keeps to the sink of its kind.
func pushPriceQuoteApprovalStatusStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := pricingv1.NewPriceQuoteApprovalServiceClient(conn)
	resp, err := upstream.GetPriceQuoteApprovalStatus(ctx, &pricingv1.GetPriceQuoteApprovalStatusRequest{PriceQuoteId: "nightly-push-price-quote-approval-status-status"})
	if err != nil {
		return fmt.Errorf("acme.pricing.v1.PriceQuoteApprovalService/GetPriceQuoteApprovalStatus: %w", err)
	}
	entry := pushPriceQuoteApprovalStatusStatusRecord{
		Status:        text.Normalize(resp.GetResult().GetStatus()),
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Number:        resp.GetPriceQuote().GetNumber(),
	}
	return deliverPushPriceQuoteApprovalStatusStatus(ctx, "synonym-validation", entry, conn)
}

// pushPriceQuoteApprovalStatusStatusSink is where pushPriceQuoteApprovalStatusStatus hands each record.
type pushPriceQuoteApprovalStatusStatusSink interface {
	Write(ctx context.Context, rec pushPriceQuoteApprovalStatusStatusRecord) error
}

// pushPriceQuoteApprovalStatusStatusRecord is what pushPriceQuoteApprovalStatusStatus keeps of each GetPriceQuoteApprovalStatus response.
type pushPriceQuoteApprovalStatusStatusRecord struct {
	Status        string
	Message       string
	CorrelationID string
	Number        string
}

// pushPriceQuoteApprovalStatusStatusOrderAmendmentCalculation writes records to acme.orders.v1.OrderAmendmentCalculationService.
type pushPriceQuoteApprovalStatusStatusOrderAmendmentCalculation struct {
	client ordersv1.OrderAmendmentCalculationServiceClient
}

func (s pushPriceQuoteApprovalStatusStatusOrderAmendmentCalculation) Write(ctx context.Context, rec pushPriceQuoteApprovalStatusStatusRecord) error {
	_, err := s.client.GetOrderAmendmentRates(ctx, &ordersv1.GetOrderAmendmentRatesRequest{OrderAmendmentId: rec.Number})
	return err
}

// pushPriceQuoteApprovalStatusStatusRestockDecisionValidation hands records to acme.returns.v1.RestockDecisionValidationService.
type pushPriceQuoteApprovalStatusStatusRestockDecisionValidation struct {
	client returnsv1.RestockDecisionValidationServiceClient
}

func (s pushPriceQuoteApprovalStatusStatusRestockDecisionValidation) Write(ctx context.Context, rec pushPriceQuoteApprovalStatusStatusRecord) error {
	_, err := s.client.ExplainRestockDecisionDecision(ctx, &returnsv1.ExplainRestockDecisionDecisionRequest{RestockDecision: &returnsv1.RestockDecision{RestockDecisionId: rec.Message}})
	return err
}

// pushPriceQuoteApprovalStatusStatusSynonymValidation writes records to acme.search.v1.SynonymValidationService.
type pushPriceQuoteApprovalStatusStatusSynonymValidation struct {
	client searchv1.SynonymValidationServiceClient
}

func (s pushPriceQuoteApprovalStatusStatusSynonymValidation) Write(ctx context.Context, rec pushPriceQuoteApprovalStatusStatusRecord) error {
	_, err := s.client.ScoreSynonym(ctx, &searchv1.ScoreSynonymRequest{SynonymId: rec.Status, Synonym: &searchv1.Synonym{SynonymId: rec.Number}})
	return err
}

// pushPriceQuoteApprovalStatusStatusLogOnly only logs, for kinds no service takes yet.
type pushPriceQuoteApprovalStatusStatusLogOnly struct{}

func (pushPriceQuoteApprovalStatusStatusLogOnly) Write(ctx context.Context, rec pushPriceQuoteApprovalStatusStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverPushPriceQuoteApprovalStatusStatus hands a record to the sink of its kind.
func deliverPushPriceQuoteApprovalStatusStatus(ctx context.Context, kind string, rec pushPriceQuoteApprovalStatusStatusRecord, conn grpc.ClientConnInterface) error {
	var sink pushPriceQuoteApprovalStatusStatusSink = pushPriceQuoteApprovalStatusStatusLogOnly{}
	switch kind {
	case "order-amendment-calculation":
		sink = pushPriceQuoteApprovalStatusStatusOrderAmendmentCalculation{client: ordersv1.NewOrderAmendmentCalculationServiceClient(conn)}
	case "restock-decision-validation":
		sink = pushPriceQuoteApprovalStatusStatusRestockDecisionValidation{client: returnsv1.NewRestockDecisionValidationServiceClient(conn)}
	case "synonym-validation":
		sink = pushPriceQuoteApprovalStatusStatusSynonymValidation{client: searchv1.NewSynonymValidationServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
