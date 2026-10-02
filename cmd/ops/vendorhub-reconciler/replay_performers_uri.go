package main

import (
	"context"
	"fmt"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	performersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/performers/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayPerformersUri reads acme.performers.v1.PerformerQueryService/SummarizePerformers and hands what it keeps to the sink of its kind.
func replayPerformersUri(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := performersv1.NewPerformerQueryServiceClient(conn)
	resp, err := origin.SummarizePerformers(ctx, &performersv1.SummarizePerformersRequest{Reason: "nightly-replay-performers-uri"})
	if err != nil {
		return fmt.Errorf("acme.performers.v1.PerformerQueryService/SummarizePerformers: %w", err)
	}
	row := replayPerformersUriRecord{
		DownloadUri: resp.GetDownloadUri(),
		ReportID:    resp.GetReportId(),
	}
	sinks := map[string]replayPerformersUriDestination{
		"restock-decision-lifecycle": replayPerformersUriRestockDecisionLifecycle{client: returnsv1.NewRestockDecisionLifecycleServiceClient(conn)},
		"seller-scorecard-sync":      replayPerformersUriSellerScorecardSync{client: sellersv1.NewSellerScorecardSyncServiceClient(conn)},
		"product-variant-workflow":   replayPerformersUriProductVariantWorkflow{client: catalogv1.NewProductVariantWorkflowServiceClient(conn)},
		"access-policy-validation":   replayPerformersUriAccessPolicyValidation{client: authorizationv1.NewAccessPolicyValidationServiceClient(conn)},
	}
	return routeReplayPerformersUri(ctx, "restock-decision-lifecycle", row, sinks)
}

// replayPerformersUriDestination is where replayPerformersUri hands each record.
type replayPerformersUriDestination interface {
	Write(ctx context.Context, rec replayPerformersUriRecord) error
}

// replayPerformersUriRecord is what replayPerformersUri keeps of each SummarizePerformers response.
type replayPerformersUriRecord struct {
	DownloadUri string
	ReportID    string
}

// replayPerformersUriRestockDecisionLifecycle hands records to acme.returns.v1.RestockDecisionLifecycleService.
type replayPerformersUriRestockDecisionLifecycle struct {
	client returnsv1.RestockDecisionLifecycleServiceClient
}

func (s replayPerformersUriRestockDecisionLifecycle) Write(ctx context.Context, rec replayPerformersUriRecord) error {
	_, err := s.client.RenewRestockDecision(ctx, &returnsv1.RenewRestockDecisionRequest{Details: &returnsv1.RenewRestockDecisionRequest_Details{ReasonCode: rec.ReportID}, Reason: rec.DownloadUri})
	return err
}

// replayPerformersUriSellerScorecardSync hands records to acme.sellers.v1.SellerScorecardSyncService.
type replayPerformersUriSellerScorecardSync struct {
	client sellersv1.SellerScorecardSyncServiceClient
}

func (s replayPerformersUriSellerScorecardSync) Write(ctx context.Context, rec replayPerformersUriRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReconcileSellerScorecards, &sellersv1.ReconcileSellerScorecardsRequest{SellerScorecard: &sellersv1.SellerScorecard{SellerScorecardId: rec.ReportID}, Details: &sellersv1.ReconcileSellerScorecardsRequest_Details{PeerRegion: rec.DownloadUri}})
	return err
}

// replayPerformersUriProductVariantWorkflow sends records to acme.catalog.v1.ProductVariantWorkflowService.
type replayPerformersUriProductVariantWorkflow struct {
	client catalogv1.ProductVariantWorkflowServiceClient
}

func (s replayPerformersUriProductVariantWorkflow) Write(ctx context.Context, rec replayPerformersUriRecord) error {
	_, err := s.client.ListProductVariantWorkflows(ctx, &catalogv1.ListProductVariantWorkflowsRequest{Filter: &catalogv1.ListProductVariantWorkflowsRequest_Filter{Query: rec.DownloadUri, Region: rec.ReportID}})
	return err
}

// replayPerformersUriAccessPolicyValidation passes records to acme.authorization.v1.AccessPolicyValidationService.
type replayPerformersUriAccessPolicyValidation struct {
	client authorizationv1.AccessPolicyValidationServiceClient
}

func (s replayPerformersUriAccessPolicyValidation) Write(ctx context.Context, rec replayPerformersUriRecord) error {
	_, err := s.client.LintAccessPolicies(ctx, &authorizationv1.LintAccessPoliciesRequest{Details: &authorizationv1.LintAccessPoliciesRequest_Details{Locale: rec.DownloadUri}})
	return err
}

// routeReplayPerformersUri hands a record to the sink registered for kind.
func routeReplayPerformersUri(ctx context.Context, kind string, rec replayPerformersUriRecord, sinks map[string]replayPerformersUriDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
