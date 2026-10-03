package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	mediav1 "github.com/hounddogai/protomap-test-golang/gen/acme/media/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"google.golang.org/grpc"
)

// backfillGetMediaAssetsMessage reads acme.media.v1.MediaAssetService/BatchGetMediaAssets and hands what it keeps to the sink of its kind.
func backfillGetMediaAssetsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := mediav1.NewMediaAssetServiceClient(conn)
	reply, err := source.BatchGetMediaAssets(ctx, &mediav1.BatchGetMediaAssetsRequest{})
	if err != nil {
		return fmt.Errorf("acme.media.v1.MediaAssetService/BatchGetMediaAssets: %w", err)
	}
	rec := backfillGetMediaAssetsMessageRecord{
		Message:       reply.GetResult().GetMessage(),
		CorrelationID: reply.GetResult().GetCorrelationId(),
		NextPageToken: reply.GetPageInfo().GetNextPageToken(),
	}
	return deliverBackfillGetMediaAssetsMessage(ctx, "warehouse-workflow", rec, conn)
}

// backfillGetMediaAssetsMessageTarget is where backfillGetMediaAssetsMessage hands each record.
type backfillGetMediaAssetsMessageTarget interface {
	Push(ctx context.Context, rec backfillGetMediaAssetsMessageRecord) error
}

// backfillGetMediaAssetsMessageRecord is what backfillGetMediaAssetsMessage keeps of each BatchGetMediaAssets response.
type backfillGetMediaAssetsMessageRecord struct {
	Message       string
	CorrelationID string
	NextPageToken string
}

// backfillGetMediaAssetsMessageCategoryQuery hands records to acme.catalog.v1.CategoryQueryService.
type backfillGetMediaAssetsMessageCategoryQuery struct {
	client catalogv1.CategoryQueryServiceClient
}

func (s backfillGetMediaAssetsMessageCategoryQuery) Push(ctx context.Context, rec backfillGetMediaAssetsMessageRecord) error {
	_, err := s.client.SuggestCategories(ctx, &catalogv1.SuggestCategoriesRequest{Page: &commonv1.PageRequest{PageToken: rec.NextPageToken}, Filter: &catalogv1.SuggestCategoriesRequest_Filter{Region: rec.Message}})
	return err
}

// backfillGetMediaAssetsMessageCustomerSegmentLifecycle hands records to acme.customers.v1.CustomerSegmentLifecycleService.
type backfillGetMediaAssetsMessageCustomerSegmentLifecycle struct {
	client customersv1.CustomerSegmentLifecycleServiceClient
}

func (s backfillGetMediaAssetsMessageCustomerSegmentLifecycle) Push(ctx context.Context, rec backfillGetMediaAssetsMessageRecord) error {
	_, err := s.client.TerminateCustomerSegment(ctx, &customersv1.TerminateCustomerSegmentRequest{Reason: rec.CorrelationID})
	return err
}

// backfillGetMediaAssetsMessageWarehouseWorkflow hands records to acme.warehousing.v1.WarehouseWorkflowService.
type backfillGetMediaAssetsMessageWarehouseWorkflow struct {
	client warehousingv1.WarehouseWorkflowServiceClient
}

func (s backfillGetMediaAssetsMessageWarehouseWorkflow) Push(ctx context.Context, rec backfillGetMediaAssetsMessageRecord) error {
	_, err := s.client.ResumeWarehouseWorkflow(ctx, &warehousingv1.ResumeWarehouseWorkflowRequest{Details: &warehousingv1.ResumeWarehouseWorkflowRequest_Details{InitiatedBy: rec.CorrelationID}})
	return err
}

// backfillGetMediaAssetsMessageLogOnly only logs, for kinds no service takes yet.
type backfillGetMediaAssetsMessageLogOnly struct{}

func (backfillGetMediaAssetsMessageLogOnly) Push(ctx context.Context, rec backfillGetMediaAssetsMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverBackfillGetMediaAssetsMessage hands a record to the sink of its kind.
func deliverBackfillGetMediaAssetsMessage(ctx context.Context, kind string, rec backfillGetMediaAssetsMessageRecord, conn grpc.ClientConnInterface) error {
	var sink backfillGetMediaAssetsMessageTarget = backfillGetMediaAssetsMessageLogOnly{}
	switch kind {
	case "category-query":
		sink = backfillGetMediaAssetsMessageCategoryQuery{client: catalogv1.NewCategoryQueryServiceClient(conn)}
	case "customer-segment-lifecycle":
		sink = backfillGetMediaAssetsMessageCustomerSegmentLifecycle{client: customersv1.NewCustomerSegmentLifecycleServiceClient(conn)}
	case "warehouse-workflow":
		sink = backfillGetMediaAssetsMessageWarehouseWorkflow{client: warehousingv1.NewWarehouseWorkflowServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
