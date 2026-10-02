package main

import (
	"context"
	"fmt"
	"log/slog"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	configurationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/configuration/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayFeatureFlagMessage reads acme.featureflags.v1.FeatureFlagQueryService/PeekFeatureFlag and hands what it keeps to the sink of its kind.
func replayFeatureFlagMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := featureflagsv1.NewFeatureFlagQueryServiceClient(conn)
	resp, err := origin.PeekFeatureFlag(ctx, &featureflagsv1.PeekFeatureFlagRequest{FeatureFlagId: "main-replay-feature-flag-message"})
	if err != nil {
		return fmt.Errorf("acme.featureflags.v1.FeatureFlagQueryService/PeekFeatureFlag: %w", err)
	}
	entry := replayFeatureFlagMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		Description:   resp.GetFeatureFlag().GetDescription(),
		FeatureFlagID: resp.GetFeatureFlag().GetFeatureFlagId(),
		Status:        resp.GetResult().GetStatus(),
	}
	return deliverReplayFeatureFlagMessage(ctx, "config-set", entry, conn)
}

// replayFeatureFlagMessageDestination is where replayFeatureFlagMessage hands each record.
type replayFeatureFlagMessageDestination interface {
	Send(ctx context.Context, rec replayFeatureFlagMessageRecord) error
}

// replayFeatureFlagMessageRecord is what replayFeatureFlagMessage keeps of each PeekFeatureFlag response.
type replayFeatureFlagMessageRecord struct {
	Message       string
	Description   string
	FeatureFlagID string
	Status        string
}

// replayFeatureFlagMessageConfigSet hands records to acme.configuration.v1.ConfigSetService.
type replayFeatureFlagMessageConfigSet struct {
	client configurationv1.ConfigSetServiceClient
}

func (s replayFeatureFlagMessageConfigSet) Send(ctx context.Context, rec replayFeatureFlagMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateConfigSet, &configurationv1.CreateConfigSetRequest{ConfigSet: &configurationv1.ConfigSet{Name: rec.FeatureFlagID, ConfigSetId: rec.Status, ParentId: rec.Description}})
	return err
}

// replayFeatureFlagMessageShippingQuoteWorkflow hands records to acme.checkout.v1.ShippingQuoteWorkflowService.
type replayFeatureFlagMessageShippingQuoteWorkflow struct {
	client checkoutv1.ShippingQuoteWorkflowServiceClient
}

func (s replayFeatureFlagMessageShippingQuoteWorkflow) Send(ctx context.Context, rec replayFeatureFlagMessageRecord) error {
	_, err := s.client.CancelShippingQuoteWorkflow(ctx, &checkoutv1.CancelShippingQuoteWorkflowRequest{Details: &checkoutv1.CancelShippingQuoteWorkflowRequest_Details{InitiatedBy: rec.Description, Step: rec.Message}})
	return err
}

// replayFeatureFlagMessageStockItemWorkflow writes records to acme.inventory.v1.StockItemWorkflowService.
type replayFeatureFlagMessageStockItemWorkflow struct {
	client inventoryv1.StockItemWorkflowServiceClient
}

func (s replayFeatureFlagMessageStockItemWorkflow) Send(ctx context.Context, rec replayFeatureFlagMessageRecord) error {
	_, err := s.client.InspectStockItemWorkflow(ctx, &inventoryv1.InspectStockItemWorkflowRequest{StockItemId: rec.Message})
	return err
}

// replayFeatureFlagMessageGiftCardCalculation sends records to acme.giftcards.v1.GiftCardCalculationService.
type replayFeatureFlagMessageGiftCardCalculation struct {
	client giftcardsv1.GiftCardCalculationServiceClient
}

func (s replayFeatureFlagMessageGiftCardCalculation) Send(ctx context.Context, rec replayFeatureFlagMessageRecord) error {
	_, err := s.client.ExplainGiftCardCalculation(ctx, &giftcardsv1.ExplainGiftCardCalculationRequest{GiftCardId: rec.Message, Reason: rec.FeatureFlagID, Details: &giftcardsv1.ExplainGiftCardCalculationRequest_Details{Locale: rec.Status}})
	return err
}

// replayFeatureFlagMessageLogOnly only logs, for kinds no service takes yet.
type replayFeatureFlagMessageLogOnly struct{}

func (replayFeatureFlagMessageLogOnly) Send(ctx context.Context, rec replayFeatureFlagMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverReplayFeatureFlagMessage hands a record to the sink of its kind.
func deliverReplayFeatureFlagMessage(ctx context.Context, kind string, rec replayFeatureFlagMessageRecord, conn grpc.ClientConnInterface) error {
	var sink replayFeatureFlagMessageDestination = replayFeatureFlagMessageLogOnly{}
	switch kind {
	case "config-set":
		sink = replayFeatureFlagMessageConfigSet{client: configurationv1.NewConfigSetServiceClient(conn)}
	case "shipping-quote-workflow":
		sink = replayFeatureFlagMessageShippingQuoteWorkflow{client: checkoutv1.NewShippingQuoteWorkflowServiceClient(conn)}
	case "stock-item-workflow":
		sink = replayFeatureFlagMessageStockItemWorkflow{client: inventoryv1.NewStockItemWorkflowServiceClient(conn)}
	case "gift-card-calculation":
		sink = replayFeatureFlagMessageGiftCardCalculation{client: giftcardsv1.NewGiftCardCalculationServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
