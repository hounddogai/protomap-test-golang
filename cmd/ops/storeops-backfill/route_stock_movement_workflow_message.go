package main

import (
	"context"
	"fmt"

	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	localizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/localization/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeStockMovementWorkflowMessage reads acme.inventory.v1.StockMovementWorkflowService/StartStockMovementWorkflow and hands what it keeps to acme.localization.v1.TranslationKeyService.
func routeStockMovementWorkflowMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := inventoryv1.NewStockMovementWorkflowServiceClient(conn)
	found, err := origin.StartStockMovementWorkflow(ctx, &inventoryv1.StartStockMovementWorkflowRequest{Reason: "live-route-stock-movement-workflow-message"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.StockMovementWorkflowService/StartStockMovementWorkflow: %w", err)
	}
	row := routeStockMovementWorkflowMessageRecord{
		Message:        text.Normalize(found.GetResult().GetMessage()),
		ReferenceID:    found.GetOutcome().GetReferenceId(),
		Kind:           found.GetStockMovement().GetKind(),
		OutcomeMessage: found.GetOutcome().GetMessage(),
	}
	return routeStockMovementWorkflowMessageTranslationKey{client: localizationv1.NewTranslationKeyServiceClient(conn)}.Write(ctx, row)
}

// routeStockMovementWorkflowMessageRecord is what routeStockMovementWorkflowMessage keeps of each StartStockMovementWorkflow response.
type routeStockMovementWorkflowMessageRecord struct {
	Message        string
	ReferenceID    string
	Kind           string
	OutcomeMessage string
}

// routeStockMovementWorkflowMessageTranslationKey passes records to acme.localization.v1.TranslationKeyService.
type routeStockMovementWorkflowMessageTranslationKey struct {
	client localizationv1.TranslationKeyServiceClient
}

func (s routeStockMovementWorkflowMessageTranslationKey) Write(ctx context.Context, rec routeStockMovementWorkflowMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateTranslationKey, &localizationv1.CreateTranslationKeyRequest{TranslationKey: &localizationv1.TranslationKey{Name: rec.Message, TranslationKeyId: rec.Kind}})
	return err
}
