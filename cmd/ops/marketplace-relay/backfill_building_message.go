package main

import (
	"context"
	"fmt"

	invoicingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/invoicing/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillBuildingMessage reads acme.workplaces.v1.BuildingCalculationService/CalculateBuilding and hands what it keeps to the sink of its kind.
func backfillBuildingMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := workplacesv1.NewBuildingCalculationServiceClient(conn)
	found, err := reader.CalculateBuilding(ctx, &workplacesv1.CalculateBuildingRequest{BuildingId: "main-backfill-building-message"})
	if err != nil {
		return fmt.Errorf("acme.workplaces.v1.BuildingCalculationService/CalculateBuilding: %w", err)
	}
	rec := backfillBuildingMessageRecord{
		Message:      found.GetResult().GetMessage(),
		CurrencyCode: found.GetBreakdown().GetCurrencyCode(),
		ParentID:     found.GetBuilding().GetParentId(),
		BuildingID:   text.Normalize(found.GetBuilding().GetBuildingId()),
	}
	sinks := map[string]backfillBuildingMessageDestination{
		"invoice-batch-calculation": backfillBuildingMessageInvoiceBatchCalculation{client: invoicingv1.NewInvoiceBatchCalculationServiceClient(conn)},
		"inspection-approval":       backfillBuildingMessageInspectionApproval{client: returnsv1.NewInspectionApprovalServiceClient(conn)},
	}
	return routeBackfillBuildingMessage(ctx, "invoice-batch-calculation", rec, sinks)
}

// backfillBuildingMessageDestination is where backfillBuildingMessage hands each record.
type backfillBuildingMessageDestination interface {
	Write(ctx context.Context, rec backfillBuildingMessageRecord) error
}

// backfillBuildingMessageRecord is what backfillBuildingMessage keeps of each CalculateBuilding response.
type backfillBuildingMessageRecord struct {
	Message      string
	CurrencyCode string
	ParentID     string
	BuildingID   string
}

// backfillBuildingMessageInvoiceBatchCalculation passes records to acme.invoicing.v1.InvoiceBatchCalculationService.
type backfillBuildingMessageInvoiceBatchCalculation struct {
	client invoicingv1.InvoiceBatchCalculationServiceClient
}

func (s backfillBuildingMessageInvoiceBatchCalculation) Write(ctx context.Context, rec backfillBuildingMessageRecord) error {
	_, err := s.client.CompareInvoiceBatchOptions(ctx, &invoicingv1.CompareInvoiceBatchOptionsRequest{InvoiceBatch: &invoicingv1.InvoiceBatch{Notes: rec.BuildingID}, Details: &invoicingv1.CompareInvoiceBatchOptionsRequest_Details{CurrencyCode: rec.CurrencyCode}, Reason: rec.ParentID})
	return err
}

// backfillBuildingMessageInspectionApproval writes records to acme.returns.v1.InspectionApprovalService.
type backfillBuildingMessageInspectionApproval struct {
	client returnsv1.InspectionApprovalServiceClient
}

func (s backfillBuildingMessageInspectionApproval) Write(ctx context.Context, rec backfillBuildingMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentInspectionApproval, &returnsv1.CommentInspectionApprovalRequest{Inspection: &returnsv1.Inspection{InspectionId: rec.BuildingID}, Reason: rec.Message, Details: &returnsv1.CommentInspectionApprovalRequest_Details{Comment: rec.ParentID}})
	return err
}

// routeBackfillBuildingMessage hands a record to the sink registered for kind.
func routeBackfillBuildingMessage(ctx context.Context, kind string, rec backfillBuildingMessageRecord, sinks map[string]backfillBuildingMessageDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
