package main

import (
	"context"
	"fmt"
	"log/slog"

	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorTrackingEventCalculationKind reads acme.shipping.v1.TrackingEventCalculationService/ExplainTrackingEventCalculation and hands what it keeps to the sink of its kind.
func mirrorTrackingEventCalculationKind(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := shippingv1.NewTrackingEventCalculationServiceClient(conn)
	resp, err := origin.ExplainTrackingEventCalculation(ctx, &shippingv1.ExplainTrackingEventCalculationRequest{Reason: "main-mirror-tracking-event-calculation-kind"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.TrackingEventCalculationService/ExplainTrackingEventCalculation: %w", err)
	}
	row := mirrorTrackingEventCalculationKindRecord{
		Kind:        resp.GetTrackingEvent().GetKind(),
		Message:     resp.GetResult().GetMessage(),
		ReferenceID: text.Normalize(resp.GetOutcome().GetReferenceId()),
	}
	return deliverMirrorTrackingEventCalculationKind(ctx, "session-validation", row, conn)
}

// mirrorTrackingEventCalculationKindWriter is where mirrorTrackingEventCalculationKind hands each record.
type mirrorTrackingEventCalculationKindWriter interface {
	Apply(ctx context.Context, rec mirrorTrackingEventCalculationKindRecord) error
}

// mirrorTrackingEventCalculationKindRecord is what mirrorTrackingEventCalculationKind keeps of each ExplainTrackingEventCalculation response.
type mirrorTrackingEventCalculationKindRecord struct {
	Kind        string
	Message     string
	ReferenceID string
}

// mirrorTrackingEventCalculationKindSessionValidation passes records to acme.identity.v1.SessionValidationService.
type mirrorTrackingEventCalculationKindSessionValidation struct {
	client identityv1.SessionValidationServiceClient
}

func (s mirrorTrackingEventCalculationKindSessionValidation) Apply(ctx context.Context, rec mirrorTrackingEventCalculationKindRecord) error {
	_, err := s.client.ScoreSession(ctx, &identityv1.ScoreSessionRequest{Session: &identityv1.Session{SessionId: rec.Message}, Reason: rec.Kind, SessionId: rec.ReferenceID})
	return err
}

// mirrorTrackingEventCalculationKindFeatureFlagValidation passes records to acme.featureflags.v1.FeatureFlagValidationService.
type mirrorTrackingEventCalculationKindFeatureFlagValidation struct {
	client featureflagsv1.FeatureFlagValidationServiceClient
}

func (s mirrorTrackingEventCalculationKindFeatureFlagValidation) Apply(ctx context.Context, rec mirrorTrackingEventCalculationKindRecord) error {
	_, err := s.client.PreviewFeatureFlag(ctx, &featureflagsv1.PreviewFeatureFlagRequest{Details: &featureflagsv1.PreviewFeatureFlagRequest_Details{Locale: rec.Kind}, FeatureFlag: &featureflagsv1.FeatureFlag{FeatureFlagId: rec.Message}, Reason: rec.ReferenceID})
	return err
}

// mirrorTrackingEventCalculationKindSearchQueryQuery writes records to acme.search.v1.SearchQueryQueryService.
type mirrorTrackingEventCalculationKindSearchQueryQuery struct {
	client searchv1.SearchQueryQueryServiceClient
}

func (s mirrorTrackingEventCalculationKindSearchQueryQuery) Apply(ctx context.Context, rec mirrorTrackingEventCalculationKindRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindSearchQueries, &searchv1.FindSearchQueriesRequest{Filter: &searchv1.FindSearchQueriesRequest_Filter{OwnerId: rec.Message, Query: rec.Kind}, OrderBy: rec.ReferenceID})
	return err
}

// mirrorTrackingEventCalculationKindLogOnly only logs, for kinds no service takes yet.
type mirrorTrackingEventCalculationKindLogOnly struct{}

func (mirrorTrackingEventCalculationKindLogOnly) Apply(ctx context.Context, rec mirrorTrackingEventCalculationKindRecord) error {
	slog.InfoContext(ctx, "no sink for record", "kind", rec.Kind)
	return nil
}

// deliverMirrorTrackingEventCalculationKind hands a record to the sink of its kind.
func deliverMirrorTrackingEventCalculationKind(ctx context.Context, kind string, rec mirrorTrackingEventCalculationKindRecord, conn grpc.ClientConnInterface) error {
	var sink mirrorTrackingEventCalculationKindWriter = mirrorTrackingEventCalculationKindLogOnly{}
	switch kind {
	case "session-validation":
		sink = mirrorTrackingEventCalculationKindSessionValidation{client: identityv1.NewSessionValidationServiceClient(conn)}
	case "feature-flag-validation":
		sink = mirrorTrackingEventCalculationKindFeatureFlagValidation{client: featureflagsv1.NewFeatureFlagValidationServiceClient(conn)}
	case "search-query-query":
		sink = mirrorTrackingEventCalculationKindSearchQueryQuery{client: searchv1.NewSearchQueryQueryServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
