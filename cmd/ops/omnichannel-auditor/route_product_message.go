package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"google.golang.org/grpc"
)

// routeProductMessage reads acme.catalog.v1.ProductQueryService/LookupProduct and hands what it keeps to acme.sellers.v1.SellerLifecycleService.
func routeProductMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := catalogv1.NewProductQueryServiceClient(conn)
	reply, err := source.LookupProduct(ctx, &catalogv1.LookupProductRequest{ProductId: "primary-route-product-message"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductQueryService/LookupProduct: %w", err)
	}
	entry := routeProductMessageRecord{
		Message:   reply.GetResult().GetMessage(),
		ProductID: reply.GetProduct().GetProductId(),
	}
	return routeProductMessageSellerLifecycle{client: sellersv1.NewSellerLifecycleServiceClient(conn)}.Send(ctx, entry)
}

// routeProductMessageRecord is what routeProductMessage keeps of each LookupProduct response.
type routeProductMessageRecord struct {
	Message   string
	ProductID string
}

// routeProductMessageSellerLifecycle writes records to acme.sellers.v1.SellerLifecycleService.
type routeProductMessageSellerLifecycle struct {
	client sellersv1.SellerLifecycleServiceClient
}

func (s routeProductMessageSellerLifecycle) Send(ctx context.Context, rec routeProductMessageRecord) error {
	_, err := s.client.ExpireSeller(ctx, &sellersv1.ExpireSellerRequest{Reason: rec.Message, Details: &sellersv1.ExpireSellerRequest_Details{ReasonCode: rec.ProductID}})
	return err
}
