package main

import (
	"context"
	"fmt"
	"log/slog"

	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	personalizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/personalization/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorInspectionID reads acme.returns.v1.InspectionLifecycleService/SuspendInspection and hands what it keeps to the sink of its kind.
func mirrorInspectionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := returnsv1.NewInspectionLifecycleServiceClient(conn)
	got, err := source.SuspendInspection(ctx, &returnsv1.SuspendInspectionRequest{Reason: "primary-mirror-inspection-id"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.InspectionLifecycleService/SuspendInspection: %w", err)
	}
	entry := mirrorInspectionIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetOutcome().GetStatus(),
	}
	return deliverMirrorInspectionID(ctx, "stock-item-approval", entry, conn)
}

// mirrorInspectionIDSink is where mirrorInspectionID hands each record.
type mirrorInspectionIDSink interface {
	Send(ctx context.Context, rec mirrorInspectionIDRecord) error
}

// mirrorInspectionIDRecord is what mirrorInspectionID keeps of each SuspendInspection response.
type mirrorInspectionIDRecord struct {
	CorrelationID string
	Status        string
}

// mirrorInspectionIDLoyaltyMemberCalculation passes records to acme.loyalty.v1.LoyaltyMemberCalculationService.
type mirrorInspectionIDLoyaltyMemberCalculation struct {
	client loyaltyv1.LoyaltyMemberCalculationServiceClient
}

func (s mirrorInspectionIDLoyaltyMemberCalculation) Send(ctx context.Context, rec mirrorInspectionIDRecord) error {
	_, err := s.client.CompareLoyaltyMemberOptions(ctx, &loyaltyv1.CompareLoyaltyMemberOptionsRequest{Reason: rec.CorrelationID, LoyaltyMemberId: rec.Status})
	return err
}

// mirrorInspectionIDProfileCalculation passes records to acme.personalization.v1.ProfileCalculationService.
type mirrorInspectionIDProfileCalculation struct {
	client personalizationv1.ProfileCalculationServiceClient
}

func (s mirrorInspectionIDProfileCalculation) Send(ctx context.Context, rec mirrorInspectionIDRecord) error {
	_, err := s.client.EstimateProfile(ctx, &personalizationv1.EstimateProfileRequest{Reason: rec.Status, ProfileId: rec.CorrelationID})
	return err
}

// mirrorInspectionIDRedemptionApproval sends records to acme.promotions.v1.RedemptionApprovalService.
type mirrorInspectionIDRedemptionApproval struct {
	client promotionsv1.RedemptionApprovalServiceClient
}

func (s mirrorInspectionIDRedemptionApproval) Send(ctx context.Context, rec mirrorInspectionIDRecord) error {
	_, err := s.client.ApproveRedemption(ctx, &promotionsv1.ApproveRedemptionRequest{Reason: rec.CorrelationID, Details: &promotionsv1.ApproveRedemptionRequest_Details{ApproverEmail: rec.Status}})
	return err
}

// mirrorInspectionIDStockItemApproval hands records to acme.inventory.v1.StockItemApprovalService.
type mirrorInspectionIDStockItemApproval struct {
	client inventoryv1.StockItemApprovalServiceClient
}

func (s mirrorInspectionIDStockItemApproval) Send(ctx context.Context, rec mirrorInspectionIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetStockItemApprovalStatus, &inventoryv1.GetStockItemApprovalStatusRequest{StockItemId: rec.Status})
	return err
}

// mirrorInspectionIDLogOnly only logs, for kinds no service takes yet.
type mirrorInspectionIDLogOnly struct{}

func (mirrorInspectionIDLogOnly) Send(ctx context.Context, rec mirrorInspectionIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverMirrorInspectionID hands a record to the sink of its kind.
func deliverMirrorInspectionID(ctx context.Context, kind string, rec mirrorInspectionIDRecord, conn grpc.ClientConnInterface) error {
	var sink mirrorInspectionIDSink = mirrorInspectionIDLogOnly{}
	switch kind {
	case "loyalty-member-calculation":
		sink = mirrorInspectionIDLoyaltyMemberCalculation{client: loyaltyv1.NewLoyaltyMemberCalculationServiceClient(conn)}
	case "profile-calculation":
		sink = mirrorInspectionIDProfileCalculation{client: personalizationv1.NewProfileCalculationServiceClient(conn)}
	case "redemption-approval":
		sink = mirrorInspectionIDRedemptionApproval{client: promotionsv1.NewRedemptionApprovalServiceClient(conn)}
	case "stock-item-approval":
		sink = mirrorInspectionIDStockItemApproval{client: inventoryv1.NewStockItemApprovalServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
