package main

import (
	"context"
	"fmt"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncDocumentID reads acme.documents.v1.DocumentService/GetDocument and hands what it keeps to the sink of its kind.
func syncDocumentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := documentsv1.NewDocumentServiceClient(conn)
	found, err := origin.GetDocument(ctx, &documentsv1.GetDocumentRequest{DocumentId: "main-sync-document-id"})
	if err != nil {
		return fmt.Errorf("acme.documents.v1.DocumentService/GetDocument: %w", err)
	}
	rec := syncDocumentIDRecord{
		DocumentID: found.GetDocument().GetDocumentId(),
		Message:    found.GetResult().GetMessage(),
		Status:     text.Normalize(found.GetResult().GetStatus()),
	}
	sinks := map[string]syncDocumentIDWriter{
		"seller-scorecard-approval": syncDocumentIDSellerScorecardApproval{client: sellersv1.NewSellerScorecardApprovalServiceClient(conn)},
		"fixed-asset-calculation":   syncDocumentIDFixedAssetCalculation{client: assetsv1.NewFixedAssetCalculationServiceClient(conn)},
		"work-order-query":          syncDocumentIDWorkOrderQuery{client: maintenancev1.NewWorkOrderQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "seller-scorecard-approval" {
			continue
		}
		if err := sink.Apply(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// syncDocumentIDWriter is where syncDocumentID hands each record.
type syncDocumentIDWriter interface {
	Apply(ctx context.Context, rec syncDocumentIDRecord) error
}

// syncDocumentIDRecord is what syncDocumentID keeps of each GetDocument response.
type syncDocumentIDRecord struct {
	DocumentID string
	Message    string
	Status     string
}

// syncDocumentIDSellerScorecardApproval hands records to acme.sellers.v1.SellerScorecardApprovalService.
type syncDocumentIDSellerScorecardApproval struct {
	client sellersv1.SellerScorecardApprovalServiceClient
}

func (s syncDocumentIDSellerScorecardApproval) Apply(ctx context.Context, rec syncDocumentIDRecord) error {
	_, err := s.client.SubmitSellerScorecard(ctx, &sellersv1.SubmitSellerScorecardRequest{SellerScorecardId: rec.Status, SellerScorecard: &sellersv1.SellerScorecard{SellerScorecardId: rec.Message, Notes: rec.DocumentID}})
	return err
}

// syncDocumentIDFixedAssetCalculation sends records to acme.assets.v1.FixedAssetCalculationService.
type syncDocumentIDFixedAssetCalculation struct {
	client assetsv1.FixedAssetCalculationServiceClient
}

func (s syncDocumentIDFixedAssetCalculation) Apply(ctx context.Context, rec syncDocumentIDRecord) error {
	_, err := s.client.ExplainFixedAssetCalculation(ctx, &assetsv1.ExplainFixedAssetCalculationRequest{Reason: rec.DocumentID, Details: &assetsv1.ExplainFixedAssetCalculationRequest_Details{Locale: rec.Status}, FixedAssetId: rec.Message})
	return err
}

// syncDocumentIDWorkOrderQuery writes records to acme.maintenance.v1.WorkOrderQueryService.
type syncDocumentIDWorkOrderQuery struct {
	client maintenancev1.WorkOrderQueryServiceClient
}

func (s syncDocumentIDWorkOrderQuery) Apply(ctx context.Context, rec syncDocumentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindWorkOrders, &maintenancev1.FindWorkOrdersRequest{Filter: &maintenancev1.FindWorkOrdersRequest_Filter{OwnerId: rec.Message, Region: rec.Status, Query: rec.DocumentID}})
	return err
}
