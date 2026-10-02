package main

import (
	"context"
	"fmt"

	datasetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datasets/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyRestockDecisionDescription reads acme.returns.v1.RestockDecisionCalculationService/SimulateRestockDecision and hands what it keeps to the sink of its kind.
func copyRestockDecisionDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := returnsv1.NewRestockDecisionCalculationServiceClient(conn)
	reply, err := source.SimulateRestockDecision(ctx, &returnsv1.SimulateRestockDecisionRequest{RestockDecisionId: "default-copy-restock-decision-description"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.RestockDecisionCalculationService/SimulateRestockDecision: %w", err)
	}
	row := copyRestockDecisionDescriptionRecord{
		Description:   reply.GetRestockDecision().GetDescription(),
		CurrencyCode:  reply.GetBreakdown().GetCurrencyCode(),
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
	}
	sinks := map[string]copyRestockDecisionDescriptionSink{
		"tracking-event-validation": copyRestockDecisionDescriptionTrackingEventValidation{client: shippingv1.NewTrackingEventValidationServiceClient(conn)},
		"dataset-query":             copyRestockDecisionDescriptionDatasetQuery{client: datasetsv1.NewDatasetQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "tracking-event-validation" {
			continue
		}
		if err := sink.Deliver(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// copyRestockDecisionDescriptionSink is where copyRestockDecisionDescription hands each record.
type copyRestockDecisionDescriptionSink interface {
	Deliver(ctx context.Context, rec copyRestockDecisionDescriptionRecord) error
}

// copyRestockDecisionDescriptionRecord is what copyRestockDecisionDescription keeps of each SimulateRestockDecision response.
type copyRestockDecisionDescriptionRecord struct {
	Description   string
	CurrencyCode  string
	CorrelationID string
}

// copyRestockDecisionDescriptionTrackingEventValidation writes records to acme.shipping.v1.TrackingEventValidationService.
type copyRestockDecisionDescriptionTrackingEventValidation struct {
	client shippingv1.TrackingEventValidationServiceClient
}

func (s copyRestockDecisionDescriptionTrackingEventValidation) Deliver(ctx context.Context, rec copyRestockDecisionDescriptionRecord) error {
	_, err := s.client.ValidateTrackingEvent(ctx, &shippingv1.ValidateTrackingEventRequest{TrackingEventId: rec.CorrelationID})
	return err
}

// copyRestockDecisionDescriptionDatasetQuery hands records to acme.datasets.v1.DatasetQueryService.
type copyRestockDecisionDescriptionDatasetQuery struct {
	client datasetsv1.DatasetQueryServiceClient
}

func (s copyRestockDecisionDescriptionDatasetQuery) Deliver(ctx context.Context, rec copyRestockDecisionDescriptionRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekDataset, &datasetsv1.PeekDatasetRequest{DatasetId: rec.CurrencyCode})
	return err
}
