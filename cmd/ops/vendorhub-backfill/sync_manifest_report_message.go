package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	payrollv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payroll/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncManifestReportMessage reads acme.shipping.v1.ManifestReportingService/DeleteManifestReport and hands what it keeps to the sink of its kind.
func syncManifestReportMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := shippingv1.NewManifestReportingServiceClient(conn)
	resp, err := reader.DeleteManifestReport(ctx, &shippingv1.DeleteManifestReportRequest{Etag: "default-sync-manifest-report-message"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ManifestReportingService/DeleteManifestReport: %w", err)
	}
	record := syncManifestReportMessageRecord{
		Message:       text.Normalize(resp.GetResult().GetMessage()),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Status:        resp.GetResult().GetStatus(),
	}
	return deliverSyncManifestReportMessage(ctx, "seller-listing-workflow", record, conn)
}

// syncManifestReportMessageTarget is where syncManifestReportMessage hands each record.
type syncManifestReportMessageTarget interface {
	Send(ctx context.Context, rec syncManifestReportMessageRecord) error
}

// syncManifestReportMessageRecord is what syncManifestReportMessage keeps of each DeleteManifestReport response.
type syncManifestReportMessageRecord struct {
	Message       string
	CorrelationID string
	Status        string
}

// syncManifestReportMessageShopperViewIntegration passes records to acme.storefront.v1.ShopperViewIntegrationService.
type syncManifestReportMessageShopperViewIntegration struct {
	client storefrontv1.ShopperViewIntegrationServiceClient
}

func (s syncManifestReportMessageShopperViewIntegration) Send(ctx context.Context, rec syncManifestReportMessageRecord) error {
	_, err := s.client.AcknowledgeShopperViewEvent(ctx, &storefrontv1.AcknowledgeShopperViewEventRequest{ShopperViewId: rec.Status})
	return err
}

// syncManifestReportMessagePayRun sends records to acme.payroll.v1.PayRunService.
type syncManifestReportMessagePayRun struct{ client payrollv1.PayRunServiceClient }

func (s syncManifestReportMessagePayRun) Send(ctx context.Context, rec syncManifestReportMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchPayRuns, &payrollv1.SearchPayRunsRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}, Filter: &payrollv1.SearchPayRunsRequest_Filter{Region: rec.Status}})
	return err
}

// syncManifestReportMessageSellerListingWorkflow passes records to acme.sellers.v1.SellerListingWorkflowService.
type syncManifestReportMessageSellerListingWorkflow struct {
	client sellersv1.SellerListingWorkflowServiceClient
}

func (s syncManifestReportMessageSellerListingWorkflow) Send(ctx context.Context, rec syncManifestReportMessageRecord) error {
	_, err := s.client.CancelSellerListingWorkflow(ctx, &sellersv1.CancelSellerListingWorkflowRequest{SellerListing: &sellersv1.SellerListing{SellerListingId: rec.CorrelationID, Code: rec.Status}})
	return err
}

// syncManifestReportMessageLogOnly only logs, for kinds no service takes yet.
type syncManifestReportMessageLogOnly struct{}

func (syncManifestReportMessageLogOnly) Send(ctx context.Context, rec syncManifestReportMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverSyncManifestReportMessage hands a record to the sink of its kind.
func deliverSyncManifestReportMessage(ctx context.Context, kind string, rec syncManifestReportMessageRecord, conn grpc.ClientConnInterface) error {
	var sink syncManifestReportMessageTarget = syncManifestReportMessageLogOnly{}
	switch kind {
	case "shopper-view-integration":
		sink = syncManifestReportMessageShopperViewIntegration{client: storefrontv1.NewShopperViewIntegrationServiceClient(conn)}
	case "pay-run":
		sink = syncManifestReportMessagePayRun{client: payrollv1.NewPayRunServiceClient(conn)}
	case "seller-listing-workflow":
		sink = syncManifestReportMessageSellerListingWorkflow{client: sellersv1.NewSellerListingWorkflowServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
