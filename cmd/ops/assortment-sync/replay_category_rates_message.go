package main

import (
	"context"
	"fmt"
	"log/slog"

	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	webbffv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webbff/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayCategoryRatesMessage reads acme.catalog.v1.CategoryCalculationService/GetCategoryRates and hands what it keeps to the sink of its kind.
func replayCategoryRatesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := catalogv1.NewCategoryCalculationServiceClient(conn)
	resp, err := upstream.GetCategoryRates(ctx, &catalogv1.GetCategoryRatesRequest{CategoryId: "primary-replay-category-rates-message"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.CategoryCalculationService/GetCategoryRates: %w", err)
	}
	entry := replayCategoryRatesMessageRecord{
		Message:  resp.GetResult().GetMessage(),
		ParentID: resp.GetCategory().GetParentId(),
	}
	return deliverReplayCategoryRatesMessage(ctx, "parcel-workflow", entry, conn)
}

// replayCategoryRatesMessageSink is where replayCategoryRatesMessage hands each record.
type replayCategoryRatesMessageSink interface {
	Apply(ctx context.Context, rec replayCategoryRatesMessageRecord) error
}

// replayCategoryRatesMessageRecord is what replayCategoryRatesMessage keeps of each GetCategoryRates response.
type replayCategoryRatesMessageRecord struct {
	Message  string
	ParentID string
}

// replayCategoryRatesMessageAttributeValidation writes records to acme.catalog.v1.AttributeValidationService.
type replayCategoryRatesMessageAttributeValidation struct {
	client catalogv1.AttributeValidationServiceClient
}

func (s replayCategoryRatesMessageAttributeValidation) Apply(ctx context.Context, rec replayCategoryRatesMessageRecord) error {
	_, err := s.client.CheckAttributeEligibility(ctx, &catalogv1.CheckAttributeEligibilityRequest{AttributeId: rec.Message, Attribute: &catalogv1.Attribute{Name: rec.ParentID}})
	return err
}

// replayCategoryRatesMessageParcelWorkflow hands records to acme.shipping.v1.ParcelWorkflowService.
type replayCategoryRatesMessageParcelWorkflow struct {
	client shippingv1.ParcelWorkflowServiceClient
}

func (s replayCategoryRatesMessageParcelWorkflow) Apply(ctx context.Context, rec replayCategoryRatesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalParcelWorkflow, &shippingv1.SignalParcelWorkflowRequest{Reason: rec.ParentID})
	return err
}

// replayCategoryRatesMessagePageComposition sends records to acme.webbff.v1.PageCompositionService.
type replayCategoryRatesMessagePageComposition struct {
	client webbffv1.PageCompositionServiceClient
}

func (s replayCategoryRatesMessagePageComposition) Apply(ctx context.Context, rec replayCategoryRatesMessageRecord) error {
	_, err := s.client.DeletePageComposition(ctx, &webbffv1.DeletePageCompositionRequest{PageCompositionId: rec.Message})
	return err
}

// replayCategoryRatesMessageBroadcast hands records to acme.broadcasts.v1.BroadcastService.
type replayCategoryRatesMessageBroadcast struct {
	client broadcastsv1.BroadcastServiceClient
}

func (s replayCategoryRatesMessageBroadcast) Apply(ctx context.Context, rec replayCategoryRatesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateBroadcast, &broadcastsv1.CreateBroadcastRequest{Broadcast: &broadcastsv1.Broadcast{Title: rec.Message}})
	return err
}

// replayCategoryRatesMessageLogOnly only logs, for kinds no service takes yet.
type replayCategoryRatesMessageLogOnly struct{}

func (replayCategoryRatesMessageLogOnly) Apply(ctx context.Context, rec replayCategoryRatesMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverReplayCategoryRatesMessage hands a record to the sink of its kind.
func deliverReplayCategoryRatesMessage(ctx context.Context, kind string, rec replayCategoryRatesMessageRecord, conn grpc.ClientConnInterface) error {
	var sink replayCategoryRatesMessageSink = replayCategoryRatesMessageLogOnly{}
	switch kind {
	case "attribute-validation":
		sink = replayCategoryRatesMessageAttributeValidation{client: catalogv1.NewAttributeValidationServiceClient(conn)}
	case "parcel-workflow":
		sink = replayCategoryRatesMessageParcelWorkflow{client: shippingv1.NewParcelWorkflowServiceClient(conn)}
	case "page-composition":
		sink = replayCategoryRatesMessagePageComposition{client: webbffv1.NewPageCompositionServiceClient(conn)}
	case "broadcast":
		sink = replayCategoryRatesMessageBroadcast{client: broadcastsv1.NewBroadcastServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
