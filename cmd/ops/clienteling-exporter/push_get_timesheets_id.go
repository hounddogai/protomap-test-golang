package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	timekeepingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/timekeeping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushGetTimesheetsID reads acme.timekeeping.v1.TimesheetService/BatchGetTimesheets and hands what it keeps to the sink of its kind.
func pushGetTimesheetsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := timekeepingv1.NewTimesheetServiceClient(conn)
	reply, err := upstream.BatchGetTimesheets(ctx, &timekeepingv1.BatchGetTimesheetsRequest{})
	if err != nil {
		return fmt.Errorf("acme.timekeeping.v1.TimesheetService/BatchGetTimesheets: %w", err)
	}
	rec := pushGetTimesheetsIDRecord{
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Status:        reply.GetResult().GetStatus(),
	}
	sinks := map[string]pushGetTimesheetsIDWriter{
		"gift-card-batch-validation": pushGetTimesheetsIDGiftCardBatchValidation{client: giftcardsv1.NewGiftCardBatchValidationServiceClient(conn)},
		"concession-stand-query":     pushGetTimesheetsIDConcessionStandQuery{client: concessionsv1.NewConcessionStandQueryServiceClient(conn)},
		"seller-approval":            pushGetTimesheetsIDSellerApproval{client: sellersv1.NewSellerApprovalServiceClient(conn)},
		"collection-approval":        pushGetTimesheetsIDCollectionApproval{client: merchandisingv1.NewCollectionApprovalServiceClient(conn)},
	}
	return routePushGetTimesheetsID(ctx, "concession-stand-query", rec, sinks)
}

// pushGetTimesheetsIDWriter is where pushGetTimesheetsID hands each record.
type pushGetTimesheetsIDWriter interface {
	Write(ctx context.Context, rec pushGetTimesheetsIDRecord) error
}

// pushGetTimesheetsIDRecord is what pushGetTimesheetsID keeps of each BatchGetTimesheets response.
type pushGetTimesheetsIDRecord struct {
	CorrelationID string
	Status        string
}

// pushGetTimesheetsIDGiftCardBatchValidation passes records to acme.giftcards.v1.GiftCardBatchValidationService.
type pushGetTimesheetsIDGiftCardBatchValidation struct {
	client giftcardsv1.GiftCardBatchValidationServiceClient
}

func (s pushGetTimesheetsIDGiftCardBatchValidation) Write(ctx context.Context, rec pushGetTimesheetsIDRecord) error {
	_, err := s.client.CheckGiftCardBatchEligibility(ctx, &giftcardsv1.CheckGiftCardBatchEligibilityRequest{GiftCardBatch: &giftcardsv1.GiftCardBatch{GiftCardBatchId: rec.Status}})
	return err
}

// pushGetTimesheetsIDConcessionStandQuery passes records to acme.concessions.v1.ConcessionStandQueryService.
type pushGetTimesheetsIDConcessionStandQuery struct {
	client concessionsv1.ConcessionStandQueryServiceClient
}

func (s pushGetTimesheetsIDConcessionStandQuery) Write(ctx context.Context, rec pushGetTimesheetsIDRecord) error {
	_, err := s.client.SuggestConcessionStands(ctx, &concessionsv1.SuggestConcessionStandsRequest{Filter: &concessionsv1.SuggestConcessionStandsRequest_Filter{Query: rec.CorrelationID}, Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}

// pushGetTimesheetsIDSellerApproval passes records to acme.sellers.v1.SellerApprovalService.
type pushGetTimesheetsIDSellerApproval struct {
	client sellersv1.SellerApprovalServiceClient
}

func (s pushGetTimesheetsIDSellerApproval) Write(ctx context.Context, rec pushGetTimesheetsIDRecord) error {
	_, err := s.client.DelegateSellerApproval(ctx, &sellersv1.DelegateSellerApprovalRequest{Seller: &sellersv1.Seller{SellerId: rec.CorrelationID}, Details: &sellersv1.DelegateSellerApprovalRequest_Details{Comment: rec.Status}})
	return err
}

// pushGetTimesheetsIDCollectionApproval hands records to acme.merchandising.v1.CollectionApprovalService.
type pushGetTimesheetsIDCollectionApproval struct {
	client merchandisingv1.CollectionApprovalServiceClient
}

func (s pushGetTimesheetsIDCollectionApproval) Write(ctx context.Context, rec pushGetTimesheetsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.EscalateCollection, &merchandisingv1.EscalateCollectionRequest{Collection: &merchandisingv1.Collection{CollectionId: rec.Status}, Details: &merchandisingv1.EscalateCollectionRequest_Details{ApproverEmail: rec.CorrelationID}})
	return err
}

// routePushGetTimesheetsID hands a record to the sink registered for kind.
func routePushGetTimesheetsID(ctx context.Context, kind string, rec pushGetTimesheetsIDRecord, sinks map[string]pushGetTimesheetsIDWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
