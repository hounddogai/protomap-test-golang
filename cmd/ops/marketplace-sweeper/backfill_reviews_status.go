package main

import (
	"context"
	"fmt"

	dispatchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/dispatch/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	performancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/performance/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillReviewsStatus reads acme.performance.v1.ReviewQueryService/FindReviews and hands what it keeps to the sink of its kind.
func backfillReviewsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := performancev1.NewReviewQueryServiceClient(conn)
	reply, err := upstream.FindReviews(ctx, &performancev1.FindReviewsRequest{OrderBy: "live-backfill-reviews-status"})
	if err != nil {
		return fmt.Errorf("acme.performance.v1.ReviewQueryService/FindReviews: %w", err)
	}
	rec := backfillReviewsStatusRecord{
		Status:        reply.GetResult().GetStatus(),
		Message:       reply.GetResult().GetMessage(),
		NextPageToken: text.Normalize(reply.GetPageInfo().GetNextPageToken()),
		CorrelationID: reply.GetResult().GetCorrelationId(),
	}
	registry := map[string]backfillReviewsStatusWriter{}
	for _, entry := range []struct {
		kind string
		sink backfillReviewsStatusWriter
	}{
		{"tier-validation", backfillReviewsStatusTierValidation{client: loyaltyv1.NewTierValidationServiceClient(conn)}},
		{"dispatch-order", backfillReviewsStatusDispatchOrder{client: dispatchv1.NewDispatchOrderServiceClient(conn)}},
		{"risk-assessment-calculation", backfillReviewsStatusRiskAssessmentCalculation{client: fraudv1.NewRiskAssessmentCalculationServiceClient(conn)}},
		{"secret", backfillReviewsStatusSecret{client: secretsv1.NewSecretServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["risk-assessment-calculation"].Apply(ctx, rec)
}

// backfillReviewsStatusWriter is where backfillReviewsStatus hands each record.
type backfillReviewsStatusWriter interface {
	Apply(ctx context.Context, rec backfillReviewsStatusRecord) error
}

// backfillReviewsStatusRecord is what backfillReviewsStatus keeps of each FindReviews response.
type backfillReviewsStatusRecord struct {
	Status        string
	Message       string
	NextPageToken string
	CorrelationID string
}

// backfillReviewsStatusTierValidation hands records to acme.loyalty.v1.TierValidationService.
type backfillReviewsStatusTierValidation struct {
	client loyaltyv1.TierValidationServiceClient
}

func (s backfillReviewsStatusTierValidation) Apply(ctx context.Context, rec backfillReviewsStatusRecord) error {
	_, err := s.client.CheckTierEligibility(ctx, &loyaltyv1.CheckTierEligibilityRequest{Reason: rec.Status, TierId: rec.CorrelationID, Details: &loyaltyv1.CheckTierEligibilityRequest_Details{Locale: rec.NextPageToken}})
	return err
}

// backfillReviewsStatusDispatchOrder hands records to acme.dispatch.v1.DispatchOrderService.
type backfillReviewsStatusDispatchOrder struct {
	client dispatchv1.DispatchOrderServiceClient
}

func (s backfillReviewsStatusDispatchOrder) Apply(ctx context.Context, rec backfillReviewsStatusRecord) error {
	_, err := s.client.SearchDispatchOrders(ctx, &dispatchv1.SearchDispatchOrdersRequest{Filter: &dispatchv1.SearchDispatchOrdersRequest_Filter{OwnerId: rec.CorrelationID}})
	return err
}

// backfillReviewsStatusRiskAssessmentCalculation hands records to acme.fraud.v1.RiskAssessmentCalculationService.
type backfillReviewsStatusRiskAssessmentCalculation struct {
	client fraudv1.RiskAssessmentCalculationServiceClient
}

func (s backfillReviewsStatusRiskAssessmentCalculation) Apply(ctx context.Context, rec backfillReviewsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CompareRiskAssessmentOptions, &fraudv1.CompareRiskAssessmentOptionsRequest{RiskAssessmentId: rec.Status})
	return err
}

// backfillReviewsStatusSecret hands records to acme.secrets.v1.SecretService.
type backfillReviewsStatusSecret struct{ client secretsv1.SecretServiceClient }

func (s backfillReviewsStatusSecret) Apply(ctx context.Context, rec backfillReviewsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.DeleteSecret, &secretsv1.DeleteSecretRequest{Etag: rec.CorrelationID, SecretId: rec.NextPageToken, Reason: rec.Message})
	return err
}
