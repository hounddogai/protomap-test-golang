package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	telehealthv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telehealth/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeCartCode reads acme.cart.v1.CartCalculationService/SimulateCart and hands what it keeps to the sink of its kind.
func routeCartCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := cartv1.NewCartCalculationServiceClient(conn)
	found, err := upstream.SimulateCart(ctx, &cartv1.SimulateCartRequest{CartId: "default-route-cart-code"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartCalculationService/SimulateCart: %w", err)
	}
	entry := routeCartCodeRecord{
		CurrencyCode:  found.GetBreakdown().GetCurrencyCode(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
	}
	return dispatchRouteCartCode(ctx, "video-visit-calculation", entry, conn)
}

// routeCartCodeWriter is where routeCartCode hands each record.
type routeCartCodeWriter interface {
	Write(ctx context.Context, rec routeCartCodeRecord) error
}

// routeCartCodeRecord is what routeCartCode keeps of each SimulateCart response.
type routeCartCodeRecord struct {
	CurrencyCode  string
	CorrelationID string
}

// routeCartCodeVideoVisitCalculation passes records to acme.telehealth.v1.VideoVisitCalculationService.
type routeCartCodeVideoVisitCalculation struct {
	client telehealthv1.VideoVisitCalculationServiceClient
}

func (s routeCartCodeVideoVisitCalculation) Write(ctx context.Context, rec routeCartCodeRecord) error {
	_, err := s.client.SimulateVideoVisit(ctx, &telehealthv1.SimulateVideoVisitRequest{Details: &telehealthv1.SimulateVideoVisitRequest_Details{CurrencyCode: rec.CurrencyCode}, VideoVisit: &telehealthv1.VideoVisit{VideoVisitId: rec.CorrelationID}})
	return err
}

// routeCartCodeSellerListingCalculation sends records to acme.sellers.v1.SellerListingCalculationService.
type routeCartCodeSellerListingCalculation struct {
	client sellersv1.SellerListingCalculationServiceClient
}

func (s routeCartCodeSellerListingCalculation) Write(ctx context.Context, rec routeCartCodeRecord) error {
	_, err := s.client.RecalculateSellerListings(ctx, &sellersv1.RecalculateSellerListingsRequest{SellerListing: &sellersv1.SellerListing{Name: rec.CorrelationID}})
	return err
}

// routeCartCodeReturnRequestApproval sends records to acme.returns.v1.ReturnRequestApprovalService.
type routeCartCodeReturnRequestApproval struct {
	client returnsv1.ReturnRequestApprovalServiceClient
}

func (s routeCartCodeReturnRequestApproval) Write(ctx context.Context, rec routeCartCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.ApproveReturnRequest, &returnsv1.ApproveReturnRequestRequest{ReturnRequestId: rec.CurrencyCode})
	return err
}

// routeCartCodeLogOnly only logs, for kinds no service takes yet.
type routeCartCodeLogOnly struct{}

func (routeCartCodeLogOnly) Write(ctx context.Context, rec routeCartCodeRecord) error {
	slog.InfoContext(ctx, "no sink for record", "currencycode", rec.CurrencyCode)
	return nil
}

// dispatchRouteCartCode picks the writer of a kind and runs it.
func dispatchRouteCartCode(ctx context.Context, kind string, rec routeCartCodeRecord, conn grpc.ClientConnInterface) error {
	write := routeCartCodeLogOnly{}.Write
	switch kind {
	case "video-visit-calculation":
		write = routeCartCodeVideoVisitCalculation{client: telehealthv1.NewVideoVisitCalculationServiceClient(conn)}.Write
	case "seller-listing-calculation":
		write = routeCartCodeSellerListingCalculation{client: sellersv1.NewSellerListingCalculationServiceClient(conn)}.Write
	case "return-request-approval":
		write = routeCartCodeReturnRequestApproval{client: returnsv1.NewReturnRequestApprovalServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
