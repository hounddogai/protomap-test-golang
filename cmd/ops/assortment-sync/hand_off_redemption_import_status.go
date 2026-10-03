package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffRedemptionImportStatus reads acme.promotions.v1.RedemptionImportService/RetryRedemptionImport and hands what it keeps to the sink of its kind.
func handOffRedemptionImportStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := promotionsv1.NewRedemptionImportServiceClient(conn)
	resp, err := upstream.RetryRedemptionImport(ctx, &promotionsv1.RetryRedemptionImportRequest{Reason: "primary-hand-off-redemption-import-status"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.RedemptionImportService/RetryRedemptionImport: %w", err)
	}
	rec := handOffRedemptionImportStatusRecord{
		Status:      resp.GetOutcome().GetStatus(),
		ReferenceID: resp.GetOutcome().GetReferenceId(),
	}
	return deliverHandOffRedemptionImportStatus(ctx, "fuel-card-query", rec, conn)
}

// handOffRedemptionImportStatusWriter is where handOffRedemptionImportStatus hands each record.
type handOffRedemptionImportStatusWriter interface {
	Send(ctx context.Context, rec handOffRedemptionImportStatusRecord) error
}

// handOffRedemptionImportStatusRecord is what handOffRedemptionImportStatus keeps of each RetryRedemptionImport response.
type handOffRedemptionImportStatusRecord struct {
	Status      string
	ReferenceID string
}

// handOffRedemptionImportStatusRedemptionReporting passes records to acme.promotions.v1.RedemptionReportingService.
type handOffRedemptionImportStatusRedemptionReporting struct {
	client promotionsv1.RedemptionReportingServiceClient
}

func (s handOffRedemptionImportStatusRedemptionReporting) Send(ctx context.Context, rec handOffRedemptionImportStatusRecord) error {
	_, err := s.client.FetchRedemptionReport(ctx, &promotionsv1.FetchRedemptionReportRequest{RedemptionId: rec.Status})
	return err
}

// handOffRedemptionImportStatusFuelCardQuery passes records to acme.fuel.v1.FuelCardQueryService.
type handOffRedemptionImportStatusFuelCardQuery struct {
	client fuelv1.FuelCardQueryServiceClient
}

func (s handOffRedemptionImportStatusFuelCardQuery) Send(ctx context.Context, rec handOffRedemptionImportStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuggestFuelCards, &fuelv1.SuggestFuelCardsRequest{Filter: &fuelv1.SuggestFuelCardsRequest_Filter{Query: rec.ReferenceID}})
	return err
}

// handOffRedemptionImportStatusProductVariantLifecycle hands records to acme.catalog.v1.ProductVariantLifecycleService.
type handOffRedemptionImportStatusProductVariantLifecycle struct {
	client catalogv1.ProductVariantLifecycleServiceClient
}

func (s handOffRedemptionImportStatusProductVariantLifecycle) Send(ctx context.Context, rec handOffRedemptionImportStatusRecord) error {
	_, err := s.client.TerminateProductVariant(ctx, &catalogv1.TerminateProductVariantRequest{Details: &catalogv1.TerminateProductVariantRequest_Details{ReasonCode: rec.Status}})
	return err
}

// handOffRedemptionImportStatusLogOnly only logs, for kinds no service takes yet.
type handOffRedemptionImportStatusLogOnly struct{}

func (handOffRedemptionImportStatusLogOnly) Send(ctx context.Context, rec handOffRedemptionImportStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverHandOffRedemptionImportStatus hands a record to the sink of its kind.
func deliverHandOffRedemptionImportStatus(ctx context.Context, kind string, rec handOffRedemptionImportStatusRecord, conn grpc.ClientConnInterface) error {
	var sink handOffRedemptionImportStatusWriter = handOffRedemptionImportStatusLogOnly{}
	switch kind {
	case "redemption-reporting":
		sink = handOffRedemptionImportStatusRedemptionReporting{client: promotionsv1.NewRedemptionReportingServiceClient(conn)}
	case "fuel-card-query":
		sink = handOffRedemptionImportStatusFuelCardQuery{client: fuelv1.NewFuelCardQueryServiceClient(conn)}
	case "product-variant-lifecycle":
		sink = handOffRedemptionImportStatusProductVariantLifecycle{client: catalogv1.NewProductVariantLifecycleServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
