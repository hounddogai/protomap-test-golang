package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	contentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/content/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayWarehousesID reads acme.warehousing.v1.WarehouseService/SearchWarehouses and hands what it keeps to the sink of its kind.
func replayWarehousesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := warehousingv1.NewWarehouseServiceClient(conn)
	resp, err := source.SearchWarehouses(ctx, &warehousingv1.SearchWarehousesRequest{OrderBy: "default-replay-warehouses-id"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.WarehouseService/SearchWarehouses: %w", err)
	}
	rec := replayWarehousesIDRecord{
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
		NextPageToken: text.Normalize(resp.GetPageInfo().GetNextPageToken()),
	}
	for _, sink := range []replayWarehousesIDSink{
		replayWarehousesIDReturnRequestQuery{client: returnsv1.NewReturnRequestQueryServiceClient(conn)},
		replayWarehousesIDArticle{client: contentv1.NewArticleServiceClient(conn)},
		replayWarehousesIDRefundReporting{client: paymentsv1.NewRefundReportingServiceClient(conn)},
	} {
		if err := sink.Push(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// replayWarehousesIDSink is where replayWarehousesID hands each record.
type replayWarehousesIDSink interface {
	Push(ctx context.Context, rec replayWarehousesIDRecord) error
}

// replayWarehousesIDRecord is what replayWarehousesID keeps of each SearchWarehouses response.
type replayWarehousesIDRecord struct {
	CorrelationID string
	NextPageToken string
}

// replayWarehousesIDReturnRequestQuery sends records to acme.returns.v1.ReturnRequestQueryService.
type replayWarehousesIDReturnRequestQuery struct {
	client returnsv1.ReturnRequestQueryServiceClient
}

func (s replayWarehousesIDReturnRequestQuery) Push(ctx context.Context, rec replayWarehousesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindReturnRequests, &returnsv1.FindReturnRequestsRequest{Page: &commonv1.PageRequest{PageToken: rec.NextPageToken}})
	return err
}

// replayWarehousesIDArticle passes records to acme.content.v1.ArticleService.
type replayWarehousesIDArticle struct {
	client contentv1.ArticleServiceClient
}

func (s replayWarehousesIDArticle) Push(ctx context.Context, rec replayWarehousesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateArticle, &contentv1.CreateArticleRequest{Article: &contentv1.Article{Number: rec.NextPageToken}, RequestId: rec.CorrelationID})
	return err
}

// replayWarehousesIDRefundReporting sends records to acme.payments.v1.RefundReportingService.
type replayWarehousesIDRefundReporting struct {
	client paymentsv1.RefundReportingServiceClient
}

func (s replayWarehousesIDRefundReporting) Push(ctx context.Context, rec replayWarehousesIDRecord) error {
	_, err := s.client.FetchRefundReport(ctx, &paymentsv1.FetchRefundReportRequest{RefundId: rec.NextPageToken})
	return err
}
