package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	toursv1 "github.com/hounddogai/protomap-test-golang/gen/acme/tours/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyRewardDescription reads acme.loyalty.v1.RewardCalculationService/SimulateReward and hands what it keeps to the sink of its kind.
func copyRewardDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := loyaltyv1.NewRewardCalculationServiceClient(conn)
	got, err := source.SimulateReward(ctx, &loyaltyv1.SimulateRewardRequest{Reason: "nightly-copy-reward-description"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.RewardCalculationService/SimulateReward: %w", err)
	}
	row := copyRewardDescriptionRecord{
		Description:  text.Normalize(got.GetReward().GetDescription()),
		RewardID:     text.Normalize(got.GetReward().GetRewardId()),
		CurrencyCode: text.Normalize(got.GetBreakdown().GetCurrencyCode()),
		Name:         got.GetReward().GetName(),
	}
	return deliverCopyRewardDescription(ctx, "cart-query", row, conn)
}

// copyRewardDescriptionDestination is where copyRewardDescription hands each record.
type copyRewardDescriptionDestination interface {
	Write(ctx context.Context, rec copyRewardDescriptionRecord) error
}

// copyRewardDescriptionRecord is what copyRewardDescription keeps of each SimulateReward response.
type copyRewardDescriptionRecord struct {
	Description  string
	RewardID     string
	CurrencyCode string
	Name         string
}

// copyRewardDescriptionCartQuery sends records to acme.cart.v1.CartQueryService.
type copyRewardDescriptionCartQuery struct{ client cartv1.CartQueryServiceClient }

func (s copyRewardDescriptionCartQuery) Write(ctx context.Context, rec copyRewardDescriptionRecord) error {
	_, err := s.client.SuggestCarts(ctx, &cartv1.SuggestCartsRequest{OrderBy: rec.CurrencyCode, Filter: &cartv1.SuggestCartsRequest_Filter{Query: rec.Name}, Page: &commonv1.PageRequest{PageToken: rec.Description}})
	return err
}

// copyRewardDescriptionAttributeCalculation passes records to acme.catalog.v1.AttributeCalculationService.
type copyRewardDescriptionAttributeCalculation struct {
	client catalogv1.AttributeCalculationServiceClient
}

func (s copyRewardDescriptionAttributeCalculation) Write(ctx context.Context, rec copyRewardDescriptionRecord) error {
	_, err := s.client.RecalculateAttributes(ctx, &catalogv1.RecalculateAttributesRequest{AttributeId: rec.RewardID})
	return err
}

// copyRewardDescriptionTour writes records to acme.tours.v1.TourService.
type copyRewardDescriptionTour struct{ client toursv1.TourServiceClient }

func (s copyRewardDescriptionTour) Write(ctx context.Context, rec copyRewardDescriptionRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetTour, &toursv1.GetTourRequest{TourId: rec.Description})
	return err
}

// copyRewardDescriptionReturnLabelLifecycle passes records to acme.returns.v1.ReturnLabelLifecycleService.
type copyRewardDescriptionReturnLabelLifecycle struct {
	client returnsv1.ReturnLabelLifecycleServiceClient
}

func (s copyRewardDescriptionReturnLabelLifecycle) Write(ctx context.Context, rec copyRewardDescriptionRecord) error {
	_, err := s.client.TerminateReturnLabel(ctx, &returnsv1.TerminateReturnLabelRequest{Reason: rec.RewardID, Details: &returnsv1.TerminateReturnLabelRequest_Details{ReasonCode: rec.CurrencyCode}, ReturnLabelId: rec.Description})
	return err
}

// copyRewardDescriptionLogOnly only logs, for kinds no service takes yet.
type copyRewardDescriptionLogOnly struct{}

func (copyRewardDescriptionLogOnly) Write(ctx context.Context, rec copyRewardDescriptionRecord) error {
	slog.InfoContext(ctx, "no sink for record", "description", rec.Description)
	return nil
}

// deliverCopyRewardDescription hands a record to the sink of its kind.
func deliverCopyRewardDescription(ctx context.Context, kind string, rec copyRewardDescriptionRecord, conn grpc.ClientConnInterface) error {
	var sink copyRewardDescriptionDestination = copyRewardDescriptionLogOnly{}
	switch kind {
	case "cart-query":
		sink = copyRewardDescriptionCartQuery{client: cartv1.NewCartQueryServiceClient(conn)}
	case "attribute-calculation":
		sink = copyRewardDescriptionAttributeCalculation{client: catalogv1.NewAttributeCalculationServiceClient(conn)}
	case "tour":
		sink = copyRewardDescriptionTour{client: toursv1.NewTourServiceClient(conn)}
	case "return-label-lifecycle":
		sink = copyRewardDescriptionReturnLabelLifecycle{client: returnsv1.NewReturnLabelLifecycleServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
