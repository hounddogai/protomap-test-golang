package main

import (
	"context"
	"fmt"
	"log/slog"

	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	forecastingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forecasting/v1"
	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	webhooksv1 "github.com/hounddogai/protomap-test-golang/gen/acme/webhooks/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportDeliveriesStatus reads acme.deliveries.v1.DeliveryQueryService/SuggestDeliveries and hands what it keeps to the sink of its kind.
func exportDeliveriesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := deliveriesv1.NewDeliveryQueryServiceClient(conn)
	found, err := origin.SuggestDeliveries(ctx, &deliveriesv1.SuggestDeliveriesRequest{OrderBy: "primary-export-deliveries-status"})
	if err != nil {
		return fmt.Errorf("acme.deliveries.v1.DeliveryQueryService/SuggestDeliveries: %w", err)
	}
	rec := exportDeliveriesStatusRecord{
		Status:        text.Normalize(found.GetResult().GetStatus()),
		NextPageToken: text.Normalize(found.GetPageInfo().GetNextPageToken()),
	}
	return deliverExportDeliveriesStatus(ctx, "ledger-account-query", rec, conn)
}

// exportDeliveriesStatusTarget is where exportDeliveriesStatus hands each record.
type exportDeliveriesStatusTarget interface {
	Apply(ctx context.Context, rec exportDeliveriesStatusRecord) error
}

// exportDeliveriesStatusRecord is what exportDeliveriesStatus keeps of each SuggestDeliveries response.
type exportDeliveriesStatusRecord struct {
	Status        string
	NextPageToken string
}

// exportDeliveriesStatusWebhookEndpointQuery passes records to acme.webhooks.v1.WebhookEndpointQueryService.
type exportDeliveriesStatusWebhookEndpointQuery struct {
	client webhooksv1.WebhookEndpointQueryServiceClient
}

func (s exportDeliveriesStatusWebhookEndpointQuery) Apply(ctx context.Context, rec exportDeliveriesStatusRecord) error {
	_, err := s.client.LookupWebhookEndpoint(ctx, &webhooksv1.LookupWebhookEndpointRequest{WebhookEndpointId: rec.NextPageToken})
	return err
}

// exportDeliveriesStatusInspectionValidation hands records to acme.returns.v1.InspectionValidationService.
type exportDeliveriesStatusInspectionValidation struct {
	client returnsv1.InspectionValidationServiceClient
}

func (s exportDeliveriesStatusInspectionValidation) Apply(ctx context.Context, rec exportDeliveriesStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckInspectionEligibility, &returnsv1.CheckInspectionEligibilityRequest{Inspection: &returnsv1.Inspection{InspectionId: rec.NextPageToken}})
	return err
}

// exportDeliveriesStatusDemandForecastQuery hands records to acme.forecasting.v1.DemandForecastQueryService.
type exportDeliveriesStatusDemandForecastQuery struct {
	client forecastingv1.DemandForecastQueryServiceClient
}

func (s exportDeliveriesStatusDemandForecastQuery) Apply(ctx context.Context, rec exportDeliveriesStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekDemandForecast, &forecastingv1.PeekDemandForecastRequest{DemandForecastId: rec.NextPageToken})
	return err
}

// exportDeliveriesStatusLedgerAccountQuery writes records to acme.ledger.v1.LedgerAccountQueryService.
type exportDeliveriesStatusLedgerAccountQuery struct {
	client ledgerv1.LedgerAccountQueryServiceClient
}

func (s exportDeliveriesStatusLedgerAccountQuery) Apply(ctx context.Context, rec exportDeliveriesStatusRecord) error {
	_, err := s.client.PeekLedgerAccount(ctx, &ledgerv1.PeekLedgerAccountRequest{LedgerAccountId: rec.Status})
	return err
}

// exportDeliveriesStatusLogOnly only logs, for kinds no service takes yet.
type exportDeliveriesStatusLogOnly struct{}

func (exportDeliveriesStatusLogOnly) Apply(ctx context.Context, rec exportDeliveriesStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverExportDeliveriesStatus hands a record to the sink of its kind.
func deliverExportDeliveriesStatus(ctx context.Context, kind string, rec exportDeliveriesStatusRecord, conn grpc.ClientConnInterface) error {
	var sink exportDeliveriesStatusTarget = exportDeliveriesStatusLogOnly{}
	switch kind {
	case "webhook-endpoint-query":
		sink = exportDeliveriesStatusWebhookEndpointQuery{client: webhooksv1.NewWebhookEndpointQueryServiceClient(conn)}
	case "inspection-validation":
		sink = exportDeliveriesStatusInspectionValidation{client: returnsv1.NewInspectionValidationServiceClient(conn)}
	case "demand-forecast-query":
		sink = exportDeliveriesStatusDemandForecastQuery{client: forecastingv1.NewDemandForecastQueryServiceClient(conn)}
	case "ledger-account-query":
		sink = exportDeliveriesStatusLedgerAccountQuery{client: ledgerv1.NewLedgerAccountQueryServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
