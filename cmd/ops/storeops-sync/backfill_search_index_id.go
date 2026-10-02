package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	lineagev1 "github.com/hounddogai/protomap-test-golang/gen/acme/lineage/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillSearchIndexID reads acme.search.v1.SearchIndexValidationService/ValidateSearchIndex and hands what it keeps to the sink of its kind.
func backfillSearchIndexID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := searchv1.NewSearchIndexValidationServiceClient(conn)
	reply, err := upstream.ValidateSearchIndex(ctx, &searchv1.ValidateSearchIndexRequest{Reason: "default-backfill-search-index-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchIndexValidationService/ValidateSearchIndex: %w", err)
	}
	rec := backfillSearchIndexIDRecord{
		SearchIndexID: reply.GetSearchIndex().GetSearchIndexId(),
		Name:          text.Normalize(reply.GetSearchIndex().GetName()),
		ReferenceID:   reply.GetOutcome().GetReferenceId(),
	}
	sinks := map[string]backfillSearchIndexIDSink{
		"shipping-quote-workflow": backfillSearchIndexIDShippingQuoteWorkflow{client: checkoutv1.NewShippingQuoteWorkflowServiceClient(conn)},
		"collection-case-query":   backfillSearchIndexIDCollectionCaseQuery{client: collectionsv1.NewCollectionCaseQueryServiceClient(conn)},
		"workspace-query":         backfillSearchIndexIDWorkspaceQuery{client: datahubv1.NewWorkspaceQueryServiceClient(conn)},
		"lineage-node-query":      backfillSearchIndexIDLineageNodeQuery{client: lineagev1.NewLineageNodeQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "lineage-node-query" {
			continue
		}
		if err := sink.Apply(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// backfillSearchIndexIDSink is where backfillSearchIndexID hands each record.
type backfillSearchIndexIDSink interface {
	Apply(ctx context.Context, rec backfillSearchIndexIDRecord) error
}

// backfillSearchIndexIDRecord is what backfillSearchIndexID keeps of each ValidateSearchIndex response.
type backfillSearchIndexIDRecord struct {
	SearchIndexID string
	Name          string
	ReferenceID   string
}

// backfillSearchIndexIDShippingQuoteWorkflow sends records to acme.checkout.v1.ShippingQuoteWorkflowService.
type backfillSearchIndexIDShippingQuoteWorkflow struct {
	client checkoutv1.ShippingQuoteWorkflowServiceClient
}

func (s backfillSearchIndexIDShippingQuoteWorkflow) Apply(ctx context.Context, rec backfillSearchIndexIDRecord) error {
	_, err := s.client.StartShippingQuoteWorkflow(ctx, &checkoutv1.StartShippingQuoteWorkflowRequest{ShippingQuoteId: rec.ReferenceID})
	return err
}

// backfillSearchIndexIDCollectionCaseQuery passes records to acme.collections.v1.CollectionCaseQueryService.
type backfillSearchIndexIDCollectionCaseQuery struct {
	client collectionsv1.CollectionCaseQueryServiceClient
}

func (s backfillSearchIndexIDCollectionCaseQuery) Apply(ctx context.Context, rec backfillSearchIndexIDRecord) error {
	_, err := s.client.PeekCollectionCase(ctx, &collectionsv1.PeekCollectionCaseRequest{CollectionCaseId: rec.ReferenceID})
	return err
}

// backfillSearchIndexIDWorkspaceQuery sends records to acme.datahub.v1.WorkspaceQueryService.
type backfillSearchIndexIDWorkspaceQuery struct {
	client datahubv1.WorkspaceQueryServiceClient
}

func (s backfillSearchIndexIDWorkspaceQuery) Apply(ctx context.Context, rec backfillSearchIndexIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindWorkspaces, &datahubv1.FindWorkspacesRequest{Page: &commonv1.PageRequest{PageToken: rec.Name}, OrderBy: rec.SearchIndexID, Filter: &datahubv1.FindWorkspacesRequest_Filter{Query: rec.ReferenceID}})
	return err
}

// backfillSearchIndexIDLineageNodeQuery hands records to acme.lineage.v1.LineageNodeQueryService.
type backfillSearchIndexIDLineageNodeQuery struct {
	client lineagev1.LineageNodeQueryServiceClient
}

func (s backfillSearchIndexIDLineageNodeQuery) Apply(ctx context.Context, rec backfillSearchIndexIDRecord) error {
	_, err := s.client.SummarizeLineageNodes(ctx, &lineagev1.SummarizeLineageNodesRequest{Reason: rec.SearchIndexID, Details: &lineagev1.SummarizeLineageNodesRequest_Details{Format: rec.Name}})
	return err
}
