package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	contentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/content/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"google.golang.org/grpc"
)

// settleArticlesToken reads acme.content.v1.ArticleService/ListArticles and hands what it keeps to the sink of its kind.
func settleArticlesToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := contentv1.NewArticleServiceClient(conn)
	got, err := origin.ListArticles(ctx, &contentv1.ListArticlesRequest{OrderBy: "main-settle-articles-token"})
	if err != nil {
		return fmt.Errorf("acme.content.v1.ArticleService/ListArticles: %w", err)
	}
	row := settleArticlesTokenRecord{
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		Status:        got.GetResult().GetStatus(),
	}
	sinks := map[string]settleArticlesTokenSink{
		"supplier":                   settleArticlesTokenSupplier{client: suppliersv1.NewSupplierServiceClient(conn)},
		"product-approval":           settleArticlesTokenProductApproval{client: catalogv1.NewProductApprovalServiceClient(conn)},
		"review-moderation-approval": settleArticlesTokenReviewModerationApproval{client: reviewsv1.NewReviewModerationApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "supplier" {
			continue
		}
		if err := sink.Send(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// settleArticlesTokenSink is where settleArticlesToken hands each record.
type settleArticlesTokenSink interface {
	Send(ctx context.Context, rec settleArticlesTokenRecord) error
}

// settleArticlesTokenRecord is what settleArticlesToken keeps of each ListArticles response.
type settleArticlesTokenRecord struct {
	NextPageToken string
	Status        string
}

// settleArticlesTokenSupplier sends records to acme.suppliers.v1.SupplierService.
type settleArticlesTokenSupplier struct {
	client suppliersv1.SupplierServiceClient
}

func (s settleArticlesTokenSupplier) Send(ctx context.Context, rec settleArticlesTokenRecord) error {
	_, err := s.client.UpdateSupplier(ctx, &suppliersv1.UpdateSupplierRequest{Supplier: &suppliersv1.Supplier{SupplierId: rec.NextPageToken}})
	return err
}

// settleArticlesTokenProductApproval writes records to acme.catalog.v1.ProductApprovalService.
type settleArticlesTokenProductApproval struct {
	client catalogv1.ProductApprovalServiceClient
}

func (s settleArticlesTokenProductApproval) Send(ctx context.Context, rec settleArticlesTokenRecord) error {
	_, err := s.client.RejectProduct(ctx, &catalogv1.RejectProductRequest{Details: &catalogv1.RejectProductRequest_Details{Comment: rec.Status}, Product: &catalogv1.Product{Code: rec.NextPageToken}})
	return err
}

// settleArticlesTokenReviewModerationApproval sends records to acme.reviews.v1.ReviewModerationApprovalService.
type settleArticlesTokenReviewModerationApproval struct {
	client reviewsv1.ReviewModerationApprovalServiceClient
}

func (s settleArticlesTokenReviewModerationApproval) Send(ctx context.Context, rec settleArticlesTokenRecord) error {
	_, err := s.client.CommentReviewModerationApproval(ctx, &reviewsv1.CommentReviewModerationApprovalRequest{Details: &reviewsv1.CommentReviewModerationApprovalRequest_Details{Comment: rec.Status}, ReviewModerationId: rec.NextPageToken})
	return err
}
