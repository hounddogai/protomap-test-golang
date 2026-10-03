package main

import (
	"context"
	"fmt"

	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncSearchIndexVersionsID reads acme.search.v1.SearchIndexHistoryService/PruneSearchIndexVersions and hands what it keeps to the sink of its kind.
func syncSearchIndexVersionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := searchv1.NewSearchIndexHistoryServiceClient(conn)
	resp, err := origin.PruneSearchIndexVersions(ctx, &searchv1.PruneSearchIndexVersionsRequest{SearchIndexId: "current-sync-search-index-versions-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchIndexHistoryService/PruneSearchIndexVersions: %w", err)
	}
	rec := syncSearchIndexVersionsIDRecord{
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
		Message:       resp.GetResult().GetMessage(),
	}
	sinks := []syncSearchIndexVersionsIDWriter{
		syncSearchIndexVersionsIDBackorderValidation{client: ordersv1.NewBackorderValidationServiceClient(conn)},
		syncSearchIndexVersionsIDShipmentApproval{client: shippingv1.NewShipmentApprovalServiceClient(conn)},
	}
	return sinks[0].Apply(ctx, rec)
}

// syncSearchIndexVersionsIDWriter is where syncSearchIndexVersionsID hands each record.
type syncSearchIndexVersionsIDWriter interface {
	Apply(ctx context.Context, rec syncSearchIndexVersionsIDRecord) error
}

// syncSearchIndexVersionsIDRecord is what syncSearchIndexVersionsID keeps of each PruneSearchIndexVersions response.
type syncSearchIndexVersionsIDRecord struct {
	CorrelationID string
	Message       string
}

// syncSearchIndexVersionsIDBackorderValidation sends records to acme.orders.v1.BackorderValidationService.
type syncSearchIndexVersionsIDBackorderValidation struct {
	client ordersv1.BackorderValidationServiceClient
}

func (s syncSearchIndexVersionsIDBackorderValidation) Apply(ctx context.Context, rec syncSearchIndexVersionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewBackorder, &ordersv1.PreviewBackorderRequest{Details: &ordersv1.PreviewBackorderRequest_Details{Locale: rec.Message}, Backorder: &ordersv1.Backorder{Subject: rec.CorrelationID}})
	return err
}

// syncSearchIndexVersionsIDShipmentApproval hands records to acme.shipping.v1.ShipmentApprovalService.
type syncSearchIndexVersionsIDShipmentApproval struct {
	client shippingv1.ShipmentApprovalServiceClient
}

func (s syncSearchIndexVersionsIDShipmentApproval) Apply(ctx context.Context, rec syncSearchIndexVersionsIDRecord) error {
	_, err := s.client.DelegateShipmentApproval(ctx, &shippingv1.DelegateShipmentApprovalRequest{Shipment: &shippingv1.Shipment{Notes: rec.CorrelationID}})
	return err
}
