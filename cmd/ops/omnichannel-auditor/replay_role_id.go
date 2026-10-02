package main

import (
	"context"
	"fmt"

	analyticsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/analytics/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayRoleID reads acme.identity.v1.RoleAdminService/RestoreRole and hands what it keeps to the sink of its kind.
func replayRoleID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := identityv1.NewRoleAdminServiceClient(conn)
	got, err := upstream.RestoreRole(ctx, &identityv1.RestoreRoleRequest{Reason: "main-replay-role-id"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.RoleAdminService/RestoreRole: %w", err)
	}
	entry := replayRoleIDRecord{
		ReferenceID: got.GetOutcome().GetReferenceId(),
		Description: got.GetRole().GetDescription(),
	}
	sinks := map[string]replayRoleIDWriter{
		"analytics-event-query":      replayRoleIDAnalyticsEventQuery{client: analyticsv1.NewAnalyticsEventQueryServiceClient(conn)},
		"seller-scorecard-lifecycle": replayRoleIDSellerScorecardLifecycle{client: sellersv1.NewSellerScorecardLifecycleServiceClient(conn)},
		"loan-application":           replayRoleIDLoanApplication{client: lendingv1.NewLoanApplicationServiceClient(conn)},
	}
	return routeReplayRoleID(ctx, "loan-application", entry, sinks)
}

// replayRoleIDWriter is where replayRoleID hands each record.
type replayRoleIDWriter interface {
	Apply(ctx context.Context, rec replayRoleIDRecord) error
}

// replayRoleIDRecord is what replayRoleID keeps of each RestoreRole response.
type replayRoleIDRecord struct {
	ReferenceID string
	Description string
}

// replayRoleIDAnalyticsEventQuery writes records to acme.analytics.v1.AnalyticsEventQueryService.
type replayRoleIDAnalyticsEventQuery struct {
	client analyticsv1.AnalyticsEventQueryServiceClient
}

func (s replayRoleIDAnalyticsEventQuery) Apply(ctx context.Context, rec replayRoleIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseAnalyticsEvents, &analyticsv1.BrowseAnalyticsEventsRequest{OrderBy: rec.ReferenceID})
	return err
}

// replayRoleIDSellerScorecardLifecycle hands records to acme.sellers.v1.SellerScorecardLifecycleService.
type replayRoleIDSellerScorecardLifecycle struct {
	client sellersv1.SellerScorecardLifecycleServiceClient
}

func (s replayRoleIDSellerScorecardLifecycle) Apply(ctx context.Context, rec replayRoleIDRecord) error {
	_, err := s.client.TerminateSellerScorecard(ctx, &sellersv1.TerminateSellerScorecardRequest{Details: &sellersv1.TerminateSellerScorecardRequest_Details{ReasonCode: rec.Description}, Reason: rec.ReferenceID})
	return err
}

// replayRoleIDLoanApplication hands records to acme.lending.v1.LoanApplicationService.
type replayRoleIDLoanApplication struct {
	client lendingv1.LoanApplicationServiceClient
}

func (s replayRoleIDLoanApplication) Apply(ctx context.Context, rec replayRoleIDRecord) error {
	_, err := s.client.SearchLoanApplications(ctx, &lendingv1.SearchLoanApplicationsRequest{Filter: &lendingv1.SearchLoanApplicationsRequest_Filter{OwnerId: rec.Description}, Page: &commonv1.PageRequest{PageToken: rec.ReferenceID}})
	return err
}

// routeReplayRoleID hands a record to the sink registered for kind.
func routeReplayRoleID(ctx context.Context, kind string, rec replayRoleIDRecord, sinks map[string]replayRoleIDWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Apply(ctx, rec)
}
