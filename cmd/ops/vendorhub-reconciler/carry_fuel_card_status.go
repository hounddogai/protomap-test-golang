package main

import (
	"context"
	"fmt"

	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	webbffv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webbff/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// carryFuelCardStatus reads acme.fuel.v1.FuelCardService/CreateFuelCard and hands what it keeps to acme.webbff.v1.PageCompositionService.
func carryFuelCardStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := fuelv1.NewFuelCardServiceClient(conn)
	reply, err := source.CreateFuelCard(ctx, &fuelv1.CreateFuelCardRequest{RequestId: "current-carry-fuel-card-status"})
	if err != nil {
		return fmt.Errorf("acme.fuel.v1.FuelCardService/CreateFuelCard: %w", err)
	}
	entry := carryFuelCardStatusRecord{
		Status:        text.Normalize(reply.GetResult().GetStatus()),
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
		FuelCardID:    reply.GetFuelCard().GetFuelCardId(),
	}
	return carryFuelCardStatusPageComposition{client: webbffv1.NewPageCompositionServiceClient(conn)}.Push(ctx, entry)
}

// carryFuelCardStatusRecord is what carryFuelCardStatus keeps of each CreateFuelCard response.
type carryFuelCardStatusRecord struct {
	Status        string
	CorrelationID string
	FuelCardID    string
}

// carryFuelCardStatusPageComposition writes records to acme.webbff.v1.PageCompositionService.
type carryFuelCardStatusPageComposition struct {
	client webbffv1.PageCompositionServiceClient
}

func (s carryFuelCardStatusPageComposition) Push(ctx context.Context, rec carryFuelCardStatusRecord) error {
	_, err := s.client.DeletePageComposition(ctx, &webbffv1.DeletePageCompositionRequest{PageCompositionId: rec.FuelCardID, Reason: rec.Status})
	return err
}
