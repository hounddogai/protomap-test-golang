package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	showsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shows/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushShiftsID reads acme.scheduling.v1.ShiftService/ListShifts and hands what it keeps to the sink of its kind.
func pushShiftsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := schedulingv1.NewShiftServiceClient(conn)
	reply, err := reader.ListShifts(ctx, &schedulingv1.ListShiftsRequest{OrderBy: "current-push-shifts-id"})
	if err != nil {
		return fmt.Errorf("acme.scheduling.v1.ShiftService/ListShifts: %w", err)
	}
	row := pushShiftsIDRecord{
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
		Message:       reply.GetResult().GetMessage(),
	}
	registry := map[string]pushShiftsIDSink{}
	for _, entry := range []struct {
		kind string
		sink pushShiftsIDSink
	}{
		{"seller-listing-calculation", pushShiftsIDSellerListingCalculation{client: sellersv1.NewSellerListingCalculationServiceClient(conn)}},
		{"return-label-calculation", pushShiftsIDReturnLabelCalculation{client: returnsv1.NewReturnLabelCalculationServiceClient(conn)}},
		{"gift-card-query", pushShiftsIDGiftCardQuery{client: giftcardsv1.NewGiftCardQueryServiceClient(conn)}},
		{"show", pushShiftsIDShow{client: showsv1.NewShowServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["seller-listing-calculation"].Send(ctx, row)
}

// pushShiftsIDSink is where pushShiftsID hands each record.
type pushShiftsIDSink interface {
	Send(ctx context.Context, rec pushShiftsIDRecord) error
}

// pushShiftsIDRecord is what pushShiftsID keeps of each ListShifts response.
type pushShiftsIDRecord struct {
	CorrelationID string
	Message       string
}

// pushShiftsIDSellerListingCalculation hands records to acme.sellers.v1.SellerListingCalculationService.
type pushShiftsIDSellerListingCalculation struct {
	client sellersv1.SellerListingCalculationServiceClient
}

func (s pushShiftsIDSellerListingCalculation) Send(ctx context.Context, rec pushShiftsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetSellerListingRates, &sellersv1.GetSellerListingRatesRequest{SellerListingId: rec.CorrelationID})
	return err
}

// pushShiftsIDReturnLabelCalculation passes records to acme.returns.v1.ReturnLabelCalculationService.
type pushShiftsIDReturnLabelCalculation struct {
	client returnsv1.ReturnLabelCalculationServiceClient
}

func (s pushShiftsIDReturnLabelCalculation) Send(ctx context.Context, rec pushShiftsIDRecord) error {
	_, err := s.client.EstimateReturnLabel(ctx, &returnsv1.EstimateReturnLabelRequest{ReturnLabel: &returnsv1.ReturnLabel{Notes: rec.Message}, Reason: rec.CorrelationID})
	return err
}

// pushShiftsIDGiftCardQuery writes records to acme.giftcards.v1.GiftCardQueryService.
type pushShiftsIDGiftCardQuery struct {
	client giftcardsv1.GiftCardQueryServiceClient
}

func (s pushShiftsIDGiftCardQuery) Send(ctx context.Context, rec pushShiftsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindGiftCards, &giftcardsv1.FindGiftCardsRequest{Filter: &giftcardsv1.FindGiftCardsRequest_Filter{OwnerId: rec.CorrelationID, Region: rec.Message}})
	return err
}

// pushShiftsIDShow writes records to acme.shows.v1.ShowService.
type pushShiftsIDShow struct{ client showsv1.ShowServiceClient }

func (s pushShiftsIDShow) Send(ctx context.Context, rec pushShiftsIDRecord) error {
	_, err := s.client.GetShow(ctx, &showsv1.GetShowRequest{ShowId: rec.Message})
	return err
}
