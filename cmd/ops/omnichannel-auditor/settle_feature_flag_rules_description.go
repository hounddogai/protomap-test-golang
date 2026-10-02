package main

import (
	"context"
	"fmt"
	"os"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	learningv1 "github.com/hounddogai/protomap-test-golang/gen/acme/learning/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleFeatureFlagRulesDescription reads acme.featureflags.v1.FeatureFlagValidationService/GetFeatureFlagRules and hands what it keeps to the sink of its kind.
func settleFeatureFlagRulesDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := featureflagsv1.NewFeatureFlagValidationServiceClient(conn)
	reply, err := upstream.GetFeatureFlagRules(ctx, &featureflagsv1.GetFeatureFlagRulesRequest{FeatureFlagId: "current-settle-feature-flag-rules-description"})
	if err != nil {
		return fmt.Errorf("acme.featureflags.v1.FeatureFlagValidationService/GetFeatureFlagRules: %w", err)
	}
	entry := settleFeatureFlagRulesDescriptionRecord{
		Description: reply.GetFeatureFlag().GetDescription(),
		Name:        text.Normalize(reply.GetFeatureFlag().GetName()),
	}
	sinks := map[string]settleFeatureFlagRulesDescriptionTarget{
		"course-query":             settleFeatureFlagRulesDescriptionCourseQuery{client: learningv1.NewCourseQueryServiceClient(conn)},
		"user-history":             settleFeatureFlagRulesDescriptionUserHistory{client: identityv1.NewUserHistoryServiceClient(conn)},
		"consent-record-reporting": settleFeatureFlagRulesDescriptionConsentRecordReporting{client: customersv1.NewConsentRecordReportingServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("SETTLE_FEATURE_FLAG_RULES_DESCRIPTION_TARGET")]
	if !ok {
		return nil
	}
	return sink.Apply(ctx, entry)
}

// settleFeatureFlagRulesDescriptionTarget is where settleFeatureFlagRulesDescription hands each record.
type settleFeatureFlagRulesDescriptionTarget interface {
	Apply(ctx context.Context, rec settleFeatureFlagRulesDescriptionRecord) error
}

// settleFeatureFlagRulesDescriptionRecord is what settleFeatureFlagRulesDescription keeps of each GetFeatureFlagRules response.
type settleFeatureFlagRulesDescriptionRecord struct {
	Description string
	Name        string
}

// settleFeatureFlagRulesDescriptionCourseQuery writes records to acme.learning.v1.CourseQueryService.
type settleFeatureFlagRulesDescriptionCourseQuery struct {
	client learningv1.CourseQueryServiceClient
}

func (s settleFeatureFlagRulesDescriptionCourseQuery) Apply(ctx context.Context, rec settleFeatureFlagRulesDescriptionRecord) error {
	_, err := grpcx.Call(ctx, s.client.CountCourses, &learningv1.CountCoursesRequest{OrderBy: rec.Description})
	return err
}

// settleFeatureFlagRulesDescriptionUserHistory writes records to acme.identity.v1.UserHistoryService.
type settleFeatureFlagRulesDescriptionUserHistory struct {
	client identityv1.UserHistoryServiceClient
}

func (s settleFeatureFlagRulesDescriptionUserHistory) Apply(ctx context.Context, rec settleFeatureFlagRulesDescriptionRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListUserVersions, &identityv1.ListUserVersionsRequest{Filter: &identityv1.ListUserVersionsRequest_Filter{OwnerId: rec.Name}})
	return err
}

// settleFeatureFlagRulesDescriptionConsentRecordReporting hands records to acme.customers.v1.ConsentRecordReportingService.
type settleFeatureFlagRulesDescriptionConsentRecordReporting struct {
	client customersv1.ConsentRecordReportingServiceClient
}

func (s settleFeatureFlagRulesDescriptionConsentRecordReporting) Apply(ctx context.Context, rec settleFeatureFlagRulesDescriptionRecord) error {
	_, err := s.client.ListConsentRecordReports(ctx, &customersv1.ListConsentRecordReportsRequest{Filter: &customersv1.ListConsentRecordReportsRequest_Filter{Query: rec.Description}})
	return err
}
