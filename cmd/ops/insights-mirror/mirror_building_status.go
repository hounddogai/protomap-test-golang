package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorBuildingStatus reads acme.workplaces.v1.BuildingService/GetBuilding and hands what it keeps to the sink of its kind.
func mirrorBuildingStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := workplacesv1.NewBuildingServiceClient(conn)
	found, err := reader.GetBuilding(ctx, &workplacesv1.GetBuildingRequest{BuildingId: "default-mirror-building-status"})
	if err != nil {
		return fmt.Errorf("acme.workplaces.v1.BuildingService/GetBuilding: %w", err)
	}
	record := mirrorBuildingStatusRecord{
		Status:        found.GetResult().GetStatus(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Name:          found.GetBuilding().GetName(),
	}
	return deliverMirrorBuildingStatus(ctx, "tier-approval", record, conn)
}

// mirrorBuildingStatusDestination is where mirrorBuildingStatus hands each record.
type mirrorBuildingStatusDestination interface {
	Forward(ctx context.Context, rec mirrorBuildingStatusRecord) error
}

// mirrorBuildingStatusRecord is what mirrorBuildingStatus keeps of each GetBuilding response.
type mirrorBuildingStatusRecord struct {
	Status        string
	CorrelationID string
	Name          string
}

// mirrorBuildingStatusTierApproval sends records to acme.loyalty.v1.TierApprovalService.
type mirrorBuildingStatusTierApproval struct {
	client loyaltyv1.TierApprovalServiceClient
}

func (s mirrorBuildingStatusTierApproval) Forward(ctx context.Context, rec mirrorBuildingStatusRecord) error {
	_, err := s.client.DelegateTierApproval(ctx, &loyaltyv1.DelegateTierApprovalRequest{Details: &loyaltyv1.DelegateTierApprovalRequest_Details{Comment: rec.Name}})
	return err
}

// mirrorBuildingStatusRedemptionApproval sends records to acme.promotions.v1.RedemptionApprovalService.
type mirrorBuildingStatusRedemptionApproval struct {
	client promotionsv1.RedemptionApprovalServiceClient
}

func (s mirrorBuildingStatusRedemptionApproval) Forward(ctx context.Context, rec mirrorBuildingStatusRecord) error {
	_, err := s.client.SubmitRedemption(ctx, &promotionsv1.SubmitRedemptionRequest{RedemptionId: rec.CorrelationID, Redemption: &promotionsv1.Redemption{RedemptionId: rec.Status, Source: rec.Name}})
	return err
}

// mirrorBuildingStatusCart sends records to acme.cart.v1.CartService.
type mirrorBuildingStatusCart struct{ client cartv1.CartServiceClient }

func (s mirrorBuildingStatusCart) Forward(ctx context.Context, rec mirrorBuildingStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneCart, &cartv1.CloneCartRequest{Cart: &cartv1.Cart{CartId: rec.Status, Number: rec.Name, Notes: rec.CorrelationID}})
	return err
}

// mirrorBuildingStatusLogOnly only logs, for kinds no service takes yet.
type mirrorBuildingStatusLogOnly struct{}

func (mirrorBuildingStatusLogOnly) Forward(ctx context.Context, rec mirrorBuildingStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverMirrorBuildingStatus hands a record to the sink of its kind.
func deliverMirrorBuildingStatus(ctx context.Context, kind string, rec mirrorBuildingStatusRecord, conn grpc.ClientConnInterface) error {
	var sink mirrorBuildingStatusDestination = mirrorBuildingStatusLogOnly{}
	switch kind {
	case "tier-approval":
		sink = mirrorBuildingStatusTierApproval{client: loyaltyv1.NewTierApprovalServiceClient(conn)}
	case "redemption-approval":
		sink = mirrorBuildingStatusRedemptionApproval{client: promotionsv1.NewRedemptionApprovalServiceClient(conn)}
	case "cart":
		sink = mirrorBuildingStatusCart{client: cartv1.NewCartServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
