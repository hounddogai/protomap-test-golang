package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	telehealthv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telehealth/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relaySellerListingCode reads acme.sellers.v1.SellerListingApprovalService/RecallSellerListing and hands what it keeps to the sink of its kind.
func relaySellerListingCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := sellersv1.NewSellerListingApprovalServiceClient(conn)
	found, err := source.RecallSellerListing(ctx, &sellersv1.RecallSellerListingRequest{Reason: "default-relay-seller-listing-code"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerListingApprovalService/RecallSellerListing: %w", err)
	}
	row := relaySellerListingCodeRecord{
		Code:        found.GetSellerListing().GetCode(),
		Status:      found.GetResult().GetStatus(),
		ReferenceID: text.Normalize(found.GetOutcome().GetReferenceId()),
	}
	registry := map[string]relaySellerListingCodeSink{}
	for _, entry := range []struct {
		kind string
		sink relaySellerListingCodeSink
	}{
		{"search-query-query", relaySellerListingCodeSearchQueryQuery{client: searchv1.NewSearchQueryQueryServiceClient(conn)}},
		{"video-visit-query", relaySellerListingCodeVideoVisitQuery{client: telehealthv1.NewVideoVisitQueryServiceClient(conn)}},
		{"shopper-view-workflow", relaySellerListingCodeShopperViewWorkflow{client: storefrontv1.NewShopperViewWorkflowServiceClient(conn)}},
		{"refund-validation", relaySellerListingCodeRefundValidation{client: paymentsv1.NewRefundValidationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["video-visit-query"].Push(ctx, row)
}

// relaySellerListingCodeSink is where relaySellerListingCode hands each record.
type relaySellerListingCodeSink interface {
	Push(ctx context.Context, rec relaySellerListingCodeRecord) error
}

// relaySellerListingCodeRecord is what relaySellerListingCode keeps of each RecallSellerListing response.
type relaySellerListingCodeRecord struct {
	Code        string
	Status      string
	ReferenceID string
}

// relaySellerListingCodeSearchQueryQuery hands records to acme.search.v1.SearchQueryQueryService.
type relaySellerListingCodeSearchQueryQuery struct {
	client searchv1.SearchQueryQueryServiceClient
}

func (s relaySellerListingCodeSearchQueryQuery) Push(ctx context.Context, rec relaySellerListingCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseSearchQueries, &searchv1.BrowseSearchQueriesRequest{Filter: &searchv1.BrowseSearchQueriesRequest_Filter{Query: rec.Status, OwnerId: rec.ReferenceID}, Page: &commonv1.PageRequest{PageToken: rec.Code}})
	return err
}

// relaySellerListingCodeVideoVisitQuery sends records to acme.telehealth.v1.VideoVisitQueryService.
type relaySellerListingCodeVideoVisitQuery struct {
	client telehealthv1.VideoVisitQueryServiceClient
}

func (s relaySellerListingCodeVideoVisitQuery) Push(ctx context.Context, rec relaySellerListingCodeRecord) error {
	_, err := s.client.SuggestVideoVisits(ctx, &telehealthv1.SuggestVideoVisitsRequest{Filter: &telehealthv1.SuggestVideoVisitsRequest_Filter{Query: rec.ReferenceID, Region: rec.Status}, OrderBy: rec.Code})
	return err
}

// relaySellerListingCodeShopperViewWorkflow passes records to acme.storefront.v1.ShopperViewWorkflowService.
type relaySellerListingCodeShopperViewWorkflow struct {
	client storefrontv1.ShopperViewWorkflowServiceClient
}

func (s relaySellerListingCodeShopperViewWorkflow) Push(ctx context.Context, rec relaySellerListingCodeRecord) error {
	_, err := s.client.ResumeShopperViewWorkflow(ctx, &storefrontv1.ResumeShopperViewWorkflowRequest{ShopperViewId: rec.Code, ShopperView: &storefrontv1.ShopperView{Code: rec.Status}})
	return err
}

// relaySellerListingCodeRefundValidation writes records to acme.payments.v1.RefundValidationService.
type relaySellerListingCodeRefundValidation struct {
	client paymentsv1.RefundValidationServiceClient
}

func (s relaySellerListingCodeRefundValidation) Push(ctx context.Context, rec relaySellerListingCodeRecord) error {
	_, err := s.client.NormalizeRefund(ctx, &paymentsv1.NormalizeRefundRequest{RefundId: rec.Status, Reason: rec.ReferenceID})
	return err
}
