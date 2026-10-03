package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillMerchandisingRuleApprovalID reads acme.merchandising.v1.MerchandisingRuleApprovalService/DelegateMerchandisingRuleApproval and hands what it keeps to the sink of its kind.
func backfillMerchandisingRuleApprovalID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)
	got, err := origin.DelegateMerchandisingRuleApproval(ctx, &merchandisingv1.DelegateMerchandisingRuleApprovalRequest{MerchandisingRuleId: "current-backfill-merchandising-rule-approval-id"})
	if err != nil {
		return fmt.Errorf("acme.merchandising.v1.MerchandisingRuleApprovalService/DelegateMerchandisingRuleApproval: %w", err)
	}
	record := backfillMerchandisingRuleApprovalIDRecord{
		ReferenceID:   text.Normalize(got.GetOutcome().GetReferenceId()),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
	}
	sinks := map[string]backfillMerchandisingRuleApprovalIDTarget{
		"payment-intent-validation": backfillMerchandisingRuleApprovalIDPaymentIntentValidation{client: checkoutv1.NewPaymentIntentValidationServiceClient(conn)},
		"search-index-history":      backfillMerchandisingRuleApprovalIDSearchIndexHistory{client: searchv1.NewSearchIndexHistoryServiceClient(conn)},
		"tier-calculation":          backfillMerchandisingRuleApprovalIDTierCalculation{client: loyaltyv1.NewTierCalculationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "tier-calculation" {
			continue
		}
		if err := sink.Write(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// backfillMerchandisingRuleApprovalIDTarget is where backfillMerchandisingRuleApprovalID hands each record.
type backfillMerchandisingRuleApprovalIDTarget interface {
	Write(ctx context.Context, rec backfillMerchandisingRuleApprovalIDRecord) error
}

// backfillMerchandisingRuleApprovalIDRecord is what backfillMerchandisingRuleApprovalID keeps of each DelegateMerchandisingRuleApproval response.
type backfillMerchandisingRuleApprovalIDRecord struct {
	ReferenceID   string
	CorrelationID string
}

// backfillMerchandisingRuleApprovalIDPaymentIntentValidation hands records to acme.checkout.v1.PaymentIntentValidationService.
type backfillMerchandisingRuleApprovalIDPaymentIntentValidation struct {
	client checkoutv1.PaymentIntentValidationServiceClient
}

func (s backfillMerchandisingRuleApprovalIDPaymentIntentValidation) Write(ctx context.Context, rec backfillMerchandisingRuleApprovalIDRecord) error {
	_, err := s.client.GetPaymentIntentRules(ctx, &checkoutv1.GetPaymentIntentRulesRequest{PaymentIntentId: rec.ReferenceID})
	return err
}

// backfillMerchandisingRuleApprovalIDSearchIndexHistory hands records to acme.search.v1.SearchIndexHistoryService.
type backfillMerchandisingRuleApprovalIDSearchIndexHistory struct {
	client searchv1.SearchIndexHistoryServiceClient
}

func (s backfillMerchandisingRuleApprovalIDSearchIndexHistory) Write(ctx context.Context, rec backfillMerchandisingRuleApprovalIDRecord) error {
	_, err := s.client.ListSearchIndexVersions(ctx, &searchv1.ListSearchIndexVersionsRequest{OrderBy: rec.ReferenceID, Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}

// backfillMerchandisingRuleApprovalIDTierCalculation sends records to acme.loyalty.v1.TierCalculationService.
type backfillMerchandisingRuleApprovalIDTierCalculation struct {
	client loyaltyv1.TierCalculationServiceClient
}

func (s backfillMerchandisingRuleApprovalIDTierCalculation) Write(ctx context.Context, rec backfillMerchandisingRuleApprovalIDRecord) error {
	_, err := s.client.GetTierRates(ctx, &loyaltyv1.GetTierRatesRequest{TierId: rec.ReferenceID})
	return err
}
