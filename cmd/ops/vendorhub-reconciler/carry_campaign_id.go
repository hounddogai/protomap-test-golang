package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryCampaignID reads acme.promotions.v1.CampaignCalculationService/EstimateCampaign and hands what it keeps to acme.cart.v1.CartService.
func carryCampaignID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewCampaignCalculationServiceClient(conn)
	reply, err := origin.EstimateCampaign(ctx, &promotionsv1.EstimateCampaignRequest{Reason: "main-carry-campaign-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.CampaignCalculationService/EstimateCampaign: %w", err)
	}
	rec := carryCampaignIDRecord{
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
		Message:       reply.GetResult().GetMessage(),
	}
	return carryCampaignIDCart{client: cartv1.NewCartServiceClient(conn)}.Write(ctx, rec)
}

// carryCampaignIDRecord is what carryCampaignID keeps of each EstimateCampaign response.
type carryCampaignIDRecord struct {
	CorrelationID string
	Message       string
}

// carryCampaignIDCart sends records to acme.cart.v1.CartService.
type carryCampaignIDCart struct{ client cartv1.CartServiceClient }

func (s carryCampaignIDCart) Write(ctx context.Context, rec carryCampaignIDRecord) error {
	_, err := s.client.SearchCarts(ctx, &cartv1.SearchCartsRequest{Filter: &cartv1.SearchCartsRequest_Filter{Region: rec.Message}, OrderBy: rec.CorrelationID})
	return err
}
