package main

import (
	"context"
	"fmt"
	"log/slog"

	payrollv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payroll/v1"
	pipelinesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pipelines/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportPayRunNotes reads acme.payroll.v1.PayRunService/CreatePayRun and hands what it keeps to the sink of its kind.
func exportPayRunNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := payrollv1.NewPayRunServiceClient(conn)
	reply, err := upstream.CreatePayRun(ctx, &payrollv1.CreatePayRunRequest{RequestId: "default-export-pay-run-notes"})
	if err != nil {
		return fmt.Errorf("acme.payroll.v1.PayRunService/CreatePayRun: %w", err)
	}
	record := exportPayRunNotesRecord{
		Notes:  reply.GetPayRun().GetNotes(),
		Number: text.Normalize(reply.GetPayRun().GetNumber()),
	}
	return deliverExportPayRunNotes(ctx, "price-override-validation", record, conn)
}

// exportPayRunNotesWriter is where exportPayRunNotes hands each record.
type exportPayRunNotesWriter interface {
	Write(ctx context.Context, rec exportPayRunNotesRecord) error
}

// exportPayRunNotesRecord is what exportPayRunNotes keeps of each CreatePayRun response.
type exportPayRunNotesRecord struct {
	Notes  string
	Number string
}

// exportPayRunNotesLandingPageIntegration sends records to acme.storefront.v1.LandingPageIntegrationService.
type exportPayRunNotesLandingPageIntegration struct {
	client storefrontv1.LandingPageIntegrationServiceClient
}

func (s exportPayRunNotesLandingPageIntegration) Write(ctx context.Context, rec exportPayRunNotesRecord) error {
	_, err := s.client.DisconnectLandingPageSource(ctx, &storefrontv1.DisconnectLandingPageSourceRequest{Details: &storefrontv1.DisconnectLandingPageSourceRequest_Details{Endpoint: rec.Notes}})
	return err
}

// exportPayRunNotesPriceQuoteValidation writes records to acme.pricing.v1.PriceQuoteValidationService.
type exportPayRunNotesPriceQuoteValidation struct {
	client pricingv1.PriceQuoteValidationServiceClient
}

func (s exportPayRunNotesPriceQuoteValidation) Write(ctx context.Context, rec exportPayRunNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewPriceQuote, &pricingv1.PreviewPriceQuoteRequest{Details: &pricingv1.PreviewPriceQuoteRequest_Details{Locale: rec.Number}})
	return err
}

// exportPayRunNotesPriceOverrideValidation hands records to acme.pricing.v1.PriceOverrideValidationService.
type exportPayRunNotesPriceOverrideValidation struct {
	client pricingv1.PriceOverrideValidationServiceClient
}

func (s exportPayRunNotesPriceOverrideValidation) Write(ctx context.Context, rec exportPayRunNotesRecord) error {
	_, err := s.client.ValidatePriceOverride(ctx, &pricingv1.ValidatePriceOverrideRequest{Reason: rec.Number, PriceOverride: &pricingv1.PriceOverride{Description: rec.Notes}})
	return err
}

// exportPayRunNotesPipelineQuery writes records to acme.pipelines.v1.PipelineQueryService.
type exportPayRunNotesPipelineQuery struct {
	client pipelinesv1.PipelineQueryServiceClient
}

func (s exportPayRunNotesPipelineQuery) Write(ctx context.Context, rec exportPayRunNotesRecord) error {
	_, err := s.client.LookupPipeline(ctx, &pipelinesv1.LookupPipelineRequest{PipelineId: rec.Notes})
	return err
}

// exportPayRunNotesLogOnly only logs, for kinds no service takes yet.
type exportPayRunNotesLogOnly struct{}

func (exportPayRunNotesLogOnly) Write(ctx context.Context, rec exportPayRunNotesRecord) error {
	slog.InfoContext(ctx, "no sink for record", "notes", rec.Notes)
	return nil
}

// deliverExportPayRunNotes hands a record to the sink of its kind.
func deliverExportPayRunNotes(ctx context.Context, kind string, rec exportPayRunNotesRecord, conn grpc.ClientConnInterface) error {
	var sink exportPayRunNotesWriter = exportPayRunNotesLogOnly{}
	switch kind {
	case "landing-page-integration":
		sink = exportPayRunNotesLandingPageIntegration{client: storefrontv1.NewLandingPageIntegrationServiceClient(conn)}
	case "price-quote-validation":
		sink = exportPayRunNotesPriceQuoteValidation{client: pricingv1.NewPriceQuoteValidationServiceClient(conn)}
	case "price-override-validation":
		sink = exportPayRunNotesPriceOverrideValidation{client: pricingv1.NewPriceOverrideValidationServiceClient(conn)}
	case "pipeline-query":
		sink = exportPayRunNotesPipelineQuery{client: pipelinesv1.NewPipelineQueryServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
