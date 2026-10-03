package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	mediav1 "github.com/hounddogai/protomap-test-golang/gen/acme/media/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// exportProductStatus reads acme.catalog.v1.ProductService/CloneProduct and hands what it keeps to the sink of its kind.
func exportProductStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := catalogv1.NewProductServiceClient(conn)
	got, err := upstream.CloneProduct(ctx, &catalogv1.CloneProductRequest{RequestId: "nightly-export-product-status"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductService/CloneProduct: %w", err)
	}
	record := exportProductStatusRecord{
		Status:        got.GetResult().GetStatus(),
		ProductID:     text.Normalize(got.GetProduct().GetProductId()),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Name:          got.GetProduct().GetName(),
	}
	return deliverExportProductStatus(ctx, "stock-item-query", record, conn)
}

// exportProductStatusWriter is where exportProductStatus hands each record.
type exportProductStatusWriter interface {
	Push(ctx context.Context, rec exportProductStatusRecord) error
}

// exportProductStatusRecord is what exportProductStatus keeps of each CloneProduct response.
type exportProductStatusRecord struct {
	Status        string
	ProductID     string
	CorrelationID string
	Name          string
}

// exportProductStatusStockItemQuery passes records to acme.inventory.v1.StockItemQueryService.
type exportProductStatusStockItemQuery struct {
	client inventoryv1.StockItemQueryServiceClient
}

func (s exportProductStatusStockItemQuery) Push(ctx context.Context, rec exportProductStatusRecord) error {
	_, err := s.client.BrowseStockItems(ctx, &inventoryv1.BrowseStockItemsRequest{Filter: &inventoryv1.BrowseStockItemsRequest_Filter{Query: rec.Name}})
	return err
}

// exportProductStatusMediaAssetQuery hands records to acme.media.v1.MediaAssetQueryService.
type exportProductStatusMediaAssetQuery struct {
	client mediav1.MediaAssetQueryServiceClient
}

func (s exportProductStatusMediaAssetQuery) Push(ctx context.Context, rec exportProductStatusRecord) error {
	_, err := s.client.SummarizeMediaAssets(ctx, &mediav1.SummarizeMediaAssetsRequest{Details: &mediav1.SummarizeMediaAssetsRequest_Details{Format: rec.Status}, Reason: rec.Name, MediaAssetId: rec.CorrelationID})
	return err
}

// exportProductStatusGiftCardTransactionCalculation hands records to acme.giftcards.v1.GiftCardTransactionCalculationService.
type exportProductStatusGiftCardTransactionCalculation struct {
	client giftcardsv1.GiftCardTransactionCalculationServiceClient
}

func (s exportProductStatusGiftCardTransactionCalculation) Push(ctx context.Context, rec exportProductStatusRecord) error {
	_, err := s.client.GetGiftCardTransactionRates(ctx, &giftcardsv1.GetGiftCardTransactionRatesRequest{GiftCardTransactionId: rec.Name})
	return err
}

// exportProductStatusLogOnly only logs, for kinds no service takes yet.
type exportProductStatusLogOnly struct{}

func (exportProductStatusLogOnly) Push(ctx context.Context, rec exportProductStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverExportProductStatus hands a record to the sink of its kind.
func deliverExportProductStatus(ctx context.Context, kind string, rec exportProductStatusRecord, conn grpc.ClientConnInterface) error {
	var sink exportProductStatusWriter = exportProductStatusLogOnly{}
	switch kind {
	case "stock-item-query":
		sink = exportProductStatusStockItemQuery{client: inventoryv1.NewStockItemQueryServiceClient(conn)}
	case "media-asset-query":
		sink = exportProductStatusMediaAssetQuery{client: mediav1.NewMediaAssetQueryServiceClient(conn)}
	case "gift-card-transaction-calculation":
		sink = exportProductStatusGiftCardTransactionCalculation{client: giftcardsv1.NewGiftCardTransactionCalculationServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
