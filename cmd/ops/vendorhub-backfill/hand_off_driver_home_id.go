package main

import (
	"context"
	"fmt"

	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	driverappv1 "github.com/hounddogai/protomap-test-golang/gen/acme/driverapp/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffDriverHomeID reads acme.driverapp.v1.DriverHomeService/CloneDriverHome and hands what it keeps to the sink of its kind.
func handOffDriverHomeID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := driverappv1.NewDriverHomeServiceClient(conn)
	found, err := source.CloneDriverHome(ctx, &driverappv1.CloneDriverHomeRequest{RequestId: "primary-hand-off-driver-home-id"})
	if err != nil {
		return fmt.Errorf("acme.driverapp.v1.DriverHomeService/CloneDriverHome: %w", err)
	}
	rec := handOffDriverHomeIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		Message:       found.GetResult().GetMessage(),
		Subject:       found.GetDriverHome().GetSubject(),
		DriverHomeID:  text.Normalize(found.GetDriverHome().GetDriverHomeId()),
	}
	registry := map[string]handOffDriverHomeIDSink{}
	for _, entry := range []struct {
		kind string
		sink handOffDriverHomeIDSink
	}{
		{"gift-card-batch-calculation", handOffDriverHomeIDGiftCardBatchCalculation{client: giftcardsv1.NewGiftCardBatchCalculationServiceClient(conn)}},
		{"work-order-query", handOffDriverHomeIDWorkOrderQuery{client: maintenancev1.NewWorkOrderQueryServiceClient(conn)}},
		{"compliance-case-calculation", handOffDriverHomeIDComplianceCaseCalculation{client: compliancev1.NewComplianceCaseCalculationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["gift-card-batch-calculation"].Forward(ctx, rec)
}

// handOffDriverHomeIDSink is where handOffDriverHomeID hands each record.
type handOffDriverHomeIDSink interface {
	Forward(ctx context.Context, rec handOffDriverHomeIDRecord) error
}

// handOffDriverHomeIDRecord is what handOffDriverHomeID keeps of each CloneDriverHome response.
type handOffDriverHomeIDRecord struct {
	CorrelationID string
	Message       string
	Subject       string
	DriverHomeID  string
}

// handOffDriverHomeIDGiftCardBatchCalculation writes records to acme.giftcards.v1.GiftCardBatchCalculationService.
type handOffDriverHomeIDGiftCardBatchCalculation struct {
	client giftcardsv1.GiftCardBatchCalculationServiceClient
}

func (s handOffDriverHomeIDGiftCardBatchCalculation) Forward(ctx context.Context, rec handOffDriverHomeIDRecord) error {
	_, err := s.client.QuoteGiftCardBatch(ctx, &giftcardsv1.QuoteGiftCardBatchRequest{GiftCardBatchId: rec.Subject})
	return err
}

// handOffDriverHomeIDWorkOrderQuery writes records to acme.maintenance.v1.WorkOrderQueryService.
type handOffDriverHomeIDWorkOrderQuery struct {
	client maintenancev1.WorkOrderQueryServiceClient
}

func (s handOffDriverHomeIDWorkOrderQuery) Forward(ctx context.Context, rec handOffDriverHomeIDRecord) error {
	_, err := s.client.BrowseWorkOrders(ctx, &maintenancev1.BrowseWorkOrdersRequest{Filter: &maintenancev1.BrowseWorkOrdersRequest_Filter{Region: rec.CorrelationID}})
	return err
}

// handOffDriverHomeIDComplianceCaseCalculation hands records to acme.compliance.v1.ComplianceCaseCalculationService.
type handOffDriverHomeIDComplianceCaseCalculation struct {
	client compliancev1.ComplianceCaseCalculationServiceClient
}

func (s handOffDriverHomeIDComplianceCaseCalculation) Forward(ctx context.Context, rec handOffDriverHomeIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateComplianceCases, &compliancev1.RecalculateComplianceCasesRequest{Reason: rec.CorrelationID, Details: &compliancev1.RecalculateComplianceCasesRequest_Details{CurrencyCode: rec.Subject}, ComplianceCase: &compliancev1.ComplianceCase{Subject: rec.DriverHomeID}})
	return err
}
