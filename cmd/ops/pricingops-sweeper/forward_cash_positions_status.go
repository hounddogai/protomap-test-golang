package main

import (
	"context"
	"fmt"
	"log/slog"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	treasuryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/treasury/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// forwardCashPositionsStatus reads acme.treasury.v1.CashPositionService/SearchCashPositions and hands what it keeps to the sink of its kind.
func forwardCashPositionsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := treasuryv1.NewCashPositionServiceClient(conn)
	got, err := upstream.SearchCashPositions(ctx, &treasuryv1.SearchCashPositionsRequest{OrderBy: "main-forward-cash-positions-status"})
	if err != nil {
		return fmt.Errorf("acme.treasury.v1.CashPositionService/SearchCashPositions: %w", err)
	}
	record := forwardCashPositionsStatusRecord{
		Status:  text.Normalize(got.GetResult().GetStatus()),
		Message: got.GetResult().GetMessage(),
	}
	return deliverForwardCashPositionsStatus(ctx, "renewal-schedule-workflow", record, conn)
}

// forwardCashPositionsStatusWriter is where forwardCashPositionsStatus hands each record.
type forwardCashPositionsStatusWriter interface {
	Apply(ctx context.Context, rec forwardCashPositionsStatusRecord) error
}

// forwardCashPositionsStatusRecord is what forwardCashPositionsStatus keeps of each SearchCashPositions response.
type forwardCashPositionsStatusRecord struct {
	Status  string
	Message string
}

// forwardCashPositionsStatusFixedAssetCalculation sends records to acme.assets.v1.FixedAssetCalculationService.
type forwardCashPositionsStatusFixedAssetCalculation struct {
	client assetsv1.FixedAssetCalculationServiceClient
}

func (s forwardCashPositionsStatusFixedAssetCalculation) Apply(ctx context.Context, rec forwardCashPositionsStatusRecord) error {
	_, err := s.client.RecalculateFixedAssets(ctx, &assetsv1.RecalculateFixedAssetsRequest{FixedAssetId: rec.Message, FixedAsset: &assetsv1.FixedAsset{Name: rec.Status}})
	return err
}

// forwardCashPositionsStatusRenewalScheduleWorkflow passes records to acme.subscriptions.v1.RenewalScheduleWorkflowService.
type forwardCashPositionsStatusRenewalScheduleWorkflow struct {
	client subscriptionsv1.RenewalScheduleWorkflowServiceClient
}

func (s forwardCashPositionsStatusRenewalScheduleWorkflow) Apply(ctx context.Context, rec forwardCashPositionsStatusRecord) error {
	_, err := s.client.StartRenewalScheduleWorkflow(ctx, &subscriptionsv1.StartRenewalScheduleWorkflowRequest{Details: &subscriptionsv1.StartRenewalScheduleWorkflowRequest_Details{Step: rec.Message}})
	return err
}

// forwardCashPositionsStatusCouponQuery passes records to acme.promotions.v1.CouponQueryService.
type forwardCashPositionsStatusCouponQuery struct {
	client promotionsv1.CouponQueryServiceClient
}

func (s forwardCashPositionsStatusCouponQuery) Apply(ctx context.Context, rec forwardCashPositionsStatusRecord) error {
	_, err := s.client.SuggestCoupons(ctx, &promotionsv1.SuggestCouponsRequest{OrderBy: rec.Message})
	return err
}

// forwardCashPositionsStatusCryptoKey hands records to acme.keymanagement.v1.CryptoKeyService.
type forwardCashPositionsStatusCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s forwardCashPositionsStatusCryptoKey) Apply(ctx context.Context, rec forwardCashPositionsStatusRecord) error {
	_, err := s.client.UpdateCryptoKey(ctx, &keymanagementv1.UpdateCryptoKeyRequest{CryptoKey: &keymanagementv1.CryptoKey{CurrencyCode: rec.Status}})
	return err
}

// forwardCashPositionsStatusLogOnly only logs, for kinds no service takes yet.
type forwardCashPositionsStatusLogOnly struct{}

func (forwardCashPositionsStatusLogOnly) Apply(ctx context.Context, rec forwardCashPositionsStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverForwardCashPositionsStatus hands a record to the sink of its kind.
func deliverForwardCashPositionsStatus(ctx context.Context, kind string, rec forwardCashPositionsStatusRecord, conn grpc.ClientConnInterface) error {
	var sink forwardCashPositionsStatusWriter = forwardCashPositionsStatusLogOnly{}
	switch kind {
	case "fixed-asset-calculation":
		sink = forwardCashPositionsStatusFixedAssetCalculation{client: assetsv1.NewFixedAssetCalculationServiceClient(conn)}
	case "renewal-schedule-workflow":
		sink = forwardCashPositionsStatusRenewalScheduleWorkflow{client: subscriptionsv1.NewRenewalScheduleWorkflowServiceClient(conn)}
	case "coupon-query":
		sink = forwardCashPositionsStatusCouponQuery{client: promotionsv1.NewCouponQueryServiceClient(conn)}
	case "crypto-key":
		sink = forwardCashPositionsStatusCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
