package main

import (
	"context"
	"fmt"
	"log/slog"

	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	onboardingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/onboarding/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeCollectionCaseSubject reads acme.collections.v1.CollectionCaseService/UpdateCollectionCase and hands what it keeps to the sink of its kind.
func routeCollectionCaseSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := collectionsv1.NewCollectionCaseServiceClient(conn)
	got, err := upstream.UpdateCollectionCase(ctx, &collectionsv1.UpdateCollectionCaseRequest{})
	if err != nil {
		return fmt.Errorf("acme.collections.v1.CollectionCaseService/UpdateCollectionCase: %w", err)
	}
	row := routeCollectionCaseSubjectRecord{
		Subject: got.GetCollectionCase().GetSubject(),
		Message: got.GetResult().GetMessage(),
	}
	return deliverRouteCollectionCaseSubject(ctx, "crypto-key", row, conn)
}

// routeCollectionCaseSubjectDestination is where routeCollectionCaseSubject hands each record.
type routeCollectionCaseSubjectDestination interface {
	Forward(ctx context.Context, rec routeCollectionCaseSubjectRecord) error
}

// routeCollectionCaseSubjectRecord is what routeCollectionCaseSubject keeps of each UpdateCollectionCase response.
type routeCollectionCaseSubjectRecord struct {
	Subject string
	Message string
}

// routeCollectionCaseSubjectCryptoKey sends records to acme.keymanagement.v1.CryptoKeyService.
type routeCollectionCaseSubjectCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s routeCollectionCaseSubjectCryptoKey) Forward(ctx context.Context, rec routeCollectionCaseSubjectRecord) error {
	_, err := s.client.CreateCryptoKey(ctx, &keymanagementv1.CreateCryptoKeyRequest{CryptoKey: &keymanagementv1.CryptoKey{CryptoKeyId: rec.Subject}})
	return err
}

// routeCollectionCaseSubjectCouponWorkflow passes records to acme.promotions.v1.CouponWorkflowService.
type routeCollectionCaseSubjectCouponWorkflow struct {
	client promotionsv1.CouponWorkflowServiceClient
}

func (s routeCollectionCaseSubjectCouponWorkflow) Forward(ctx context.Context, rec routeCollectionCaseSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.AdvanceCouponWorkflow, &promotionsv1.AdvanceCouponWorkflowRequest{Coupon: &promotionsv1.Coupon{CurrencyCode: rec.Message}})
	return err
}

// routeCollectionCaseSubjectSellerScorecardApproval hands records to acme.sellers.v1.SellerScorecardApprovalService.
type routeCollectionCaseSubjectSellerScorecardApproval struct {
	client sellersv1.SellerScorecardApprovalServiceClient
}

func (s routeCollectionCaseSubjectSellerScorecardApproval) Forward(ctx context.Context, rec routeCollectionCaseSubjectRecord) error {
	_, err := s.client.EscalateSellerScorecard(ctx, &sellersv1.EscalateSellerScorecardRequest{SellerScorecardId: rec.Subject})
	return err
}

// routeCollectionCaseSubjectOnboardingPlanCalculation passes records to acme.onboarding.v1.OnboardingPlanCalculationService.
type routeCollectionCaseSubjectOnboardingPlanCalculation struct {
	client onboardingv1.OnboardingPlanCalculationServiceClient
}

func (s routeCollectionCaseSubjectOnboardingPlanCalculation) Forward(ctx context.Context, rec routeCollectionCaseSubjectRecord) error {
	_, err := s.client.QuoteOnboardingPlan(ctx, &onboardingv1.QuoteOnboardingPlanRequest{OnboardingPlanId: rec.Subject})
	return err
}

// routeCollectionCaseSubjectLogOnly only logs, for kinds no service takes yet.
type routeCollectionCaseSubjectLogOnly struct{}

func (routeCollectionCaseSubjectLogOnly) Forward(ctx context.Context, rec routeCollectionCaseSubjectRecord) error {
	slog.InfoContext(ctx, "no sink for record", "subject", rec.Subject)
	return nil
}

// deliverRouteCollectionCaseSubject hands a record to the sink of its kind.
func deliverRouteCollectionCaseSubject(ctx context.Context, kind string, rec routeCollectionCaseSubjectRecord, conn grpc.ClientConnInterface) error {
	var sink routeCollectionCaseSubjectDestination = routeCollectionCaseSubjectLogOnly{}
	switch kind {
	case "crypto-key":
		sink = routeCollectionCaseSubjectCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)}
	case "coupon-workflow":
		sink = routeCollectionCaseSubjectCouponWorkflow{client: promotionsv1.NewCouponWorkflowServiceClient(conn)}
	case "seller-scorecard-approval":
		sink = routeCollectionCaseSubjectSellerScorecardApproval{client: sellersv1.NewSellerScorecardApprovalServiceClient(conn)}
	case "onboarding-plan-calculation":
		sink = routeCollectionCaseSubjectOnboardingPlanCalculation{client: onboardingv1.NewOnboardingPlanCalculationServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
