package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleSubscriptionPlansStatus reads acme.subscriptions.v1.SubscriptionPlanValidationService/LintSubscriptionPlans and hands what it keeps to the sink of its kind.
func settleSubscriptionPlansStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := subscriptionsv1.NewSubscriptionPlanValidationServiceClient(conn)
	resp, err := reader.LintSubscriptionPlans(ctx, &subscriptionsv1.LintSubscriptionPlansRequest{SubscriptionPlanId: "default-settle-subscription-plans-status"})
	if err != nil {
		return fmt.Errorf("acme.subscriptions.v1.SubscriptionPlanValidationService/LintSubscriptionPlans: %w", err)
	}
	row := settleSubscriptionPlansStatusRecord{
		Status:  resp.GetOutcome().GetStatus(),
		Message: resp.GetOutcome().GetMessage(),
	}
	registry := map[string]settleSubscriptionPlansStatusSink{}
	for _, entry := range []struct {
		kind string
		sink settleSubscriptionPlansStatusSink
	}{
		{"manifest-sync", settleSubscriptionPlansStatusManifestSync{client: shippingv1.NewManifestSyncServiceClient(conn)}},
		{"consent-record-approval", settleSubscriptionPlansStatusConsentRecordApproval{client: customersv1.NewConsentRecordApprovalServiceClient(conn)}},
		{"seller", settleSubscriptionPlansStatusSeller{client: sellersv1.NewSellerServiceClient(conn)}},
		{"promotion", settleSubscriptionPlansStatusPromotion{client: promotionsv1.NewPromotionServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["promotion"].Forward(ctx, row)
}

// settleSubscriptionPlansStatusSink is where settleSubscriptionPlansStatus hands each record.
type settleSubscriptionPlansStatusSink interface {
	Forward(ctx context.Context, rec settleSubscriptionPlansStatusRecord) error
}

// settleSubscriptionPlansStatusRecord is what settleSubscriptionPlansStatus keeps of each LintSubscriptionPlans response.
type settleSubscriptionPlansStatusRecord struct {
	Status  string
	Message string
}

// settleSubscriptionPlansStatusManifestSync writes records to acme.shipping.v1.ManifestSyncService.
type settleSubscriptionPlansStatusManifestSync struct {
	client shippingv1.ManifestSyncServiceClient
}

func (s settleSubscriptionPlansStatusManifestSync) Forward(ctx context.Context, rec settleSubscriptionPlansStatusRecord) error {
	_, err := s.client.PushManifest(ctx, &shippingv1.PushManifestRequest{Details: &shippingv1.PushManifestRequest_Details{Cursor: rec.Message, Resolution: rec.Status}})
	return err
}

// settleSubscriptionPlansStatusConsentRecordApproval writes records to acme.customers.v1.ConsentRecordApprovalService.
type settleSubscriptionPlansStatusConsentRecordApproval struct {
	client customersv1.ConsentRecordApprovalServiceClient
}

func (s settleSubscriptionPlansStatusConsentRecordApproval) Forward(ctx context.Context, rec settleSubscriptionPlansStatusRecord) error {
	_, err := s.client.RejectConsentRecord(ctx, &customersv1.RejectConsentRecordRequest{Reason: rec.Status, Details: &customersv1.RejectConsentRecordRequest_Details{Comment: rec.Message}})
	return err
}

// settleSubscriptionPlansStatusSeller hands records to acme.sellers.v1.SellerService.
type settleSubscriptionPlansStatusSeller struct{ client sellersv1.SellerServiceClient }

func (s settleSubscriptionPlansStatusSeller) Forward(ctx context.Context, rec settleSubscriptionPlansStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListSellers, &sellersv1.ListSellersRequest{Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}

// settleSubscriptionPlansStatusPromotion hands records to acme.promotions.v1.PromotionService.
type settleSubscriptionPlansStatusPromotion struct {
	client promotionsv1.PromotionServiceClient
}

func (s settleSubscriptionPlansStatusPromotion) Forward(ctx context.Context, rec settleSubscriptionPlansStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.DeletePromotion, &promotionsv1.DeletePromotionRequest{PromotionId: rec.Message, Etag: rec.Status})
	return err
}
