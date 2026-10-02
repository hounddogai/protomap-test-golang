package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushSellerScorecardReportsToken reads acme.sellers.v1.SellerScorecardReportingService/ListSellerScorecardReports and hands what it keeps to the sink of its kind.
func pushSellerScorecardReportsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := sellersv1.NewSellerScorecardReportingServiceClient(conn)
	got, err := source.ListSellerScorecardReports(ctx, &sellersv1.ListSellerScorecardReportsRequest{OrderBy: "live-push-seller-scorecard-reports-token"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerScorecardReportingService/ListSellerScorecardReports: %w", err)
	}
	rec := pushSellerScorecardReportsTokenRecord{
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
	}
	registry := map[string]pushSellerScorecardReportsTokenWriter{}
	for _, entry := range []struct {
		kind string
		sink pushSellerScorecardReportsTokenWriter
	}{
		{"order-note-import", pushSellerScorecardReportsTokenOrderNoteImport{client: ordersv1.NewOrderNoteImportServiceClient(conn)}},
		{"api-credential-notification", pushSellerScorecardReportsTokenAPICredentialNotification{client: identityv1.NewApiCredentialNotificationServiceClient(conn)}},
		{"brand-calculation", pushSellerScorecardReportsTokenBrandCalculation{client: catalogv1.NewBrandCalculationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["order-note-import"].Apply(ctx, rec)
}

// pushSellerScorecardReportsTokenWriter is where pushSellerScorecardReportsToken hands each record.
type pushSellerScorecardReportsTokenWriter interface {
	Apply(ctx context.Context, rec pushSellerScorecardReportsTokenRecord) error
}

// pushSellerScorecardReportsTokenRecord is what pushSellerScorecardReportsToken keeps of each ListSellerScorecardReports response.
type pushSellerScorecardReportsTokenRecord struct {
	NextPageToken string
	CorrelationID string
}

// pushSellerScorecardReportsTokenOrderNoteImport hands records to acme.orders.v1.OrderNoteImportService.
type pushSellerScorecardReportsTokenOrderNoteImport struct {
	client ordersv1.OrderNoteImportServiceClient
}

func (s pushSellerScorecardReportsTokenOrderNoteImport) Apply(ctx context.Context, rec pushSellerScorecardReportsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryOrderNoteImport, &ordersv1.RetryOrderNoteImportRequest{Reason: rec.NextPageToken})
	return err
}

// pushSellerScorecardReportsTokenAPICredentialNotification hands records to acme.identity.v1.ApiCredentialNotificationService.
type pushSellerScorecardReportsTokenAPICredentialNotification struct {
	client identityv1.ApiCredentialNotificationServiceClient
}

func (s pushSellerScorecardReportsTokenAPICredentialNotification) Apply(ctx context.Context, rec pushSellerScorecardReportsTokenRecord) error {
	_, err := s.client.GetApiCredentialPreferences(ctx, &identityv1.GetApiCredentialPreferencesRequest{ApiCredentialId: rec.CorrelationID})
	return err
}

// pushSellerScorecardReportsTokenBrandCalculation sends records to acme.catalog.v1.BrandCalculationService.
type pushSellerScorecardReportsTokenBrandCalculation struct {
	client catalogv1.BrandCalculationServiceClient
}

func (s pushSellerScorecardReportsTokenBrandCalculation) Apply(ctx context.Context, rec pushSellerScorecardReportsTokenRecord) error {
	_, err := s.client.GetBrandRates(ctx, &catalogv1.GetBrandRatesRequest{BrandId: rec.NextPageToken})
	return err
}
