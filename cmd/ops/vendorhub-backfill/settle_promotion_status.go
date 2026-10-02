package main

import (
	"context"
	"fmt"
	"os"

	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"google.golang.org/grpc"
)

// settlePromotionStatus reads acme.promotions.v1.PromotionApprovalService/ApprovePromotion and hands what it keeps to the sink of its kind.
func settlePromotionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := promotionsv1.NewPromotionApprovalServiceClient(conn)
	reply, err := source.ApprovePromotion(ctx, &promotionsv1.ApprovePromotionRequest{PromotionId: "main-settle-promotion-status"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionApprovalService/ApprovePromotion: %w", err)
	}
	row := settlePromotionStatusRecord{
		Status:       reply.GetOutcome().GetStatus(),
		ResultStatus: reply.GetResult().GetStatus(),
	}
	sinks := map[string]settlePromotionStatusWriter{
		"concession-stand":      settlePromotionStatusConcessionStand{client: concessionsv1.NewConcessionStandServiceClient(conn)},
		"collection-case-query": settlePromotionStatusCollectionCaseQuery{client: collectionsv1.NewCollectionCaseQueryServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("SETTLE_PROMOTION_STATUS_TARGET")]
	if !ok {
		return nil
	}
	return sink.Write(ctx, row)
}

// settlePromotionStatusWriter is where settlePromotionStatus hands each record.
type settlePromotionStatusWriter interface {
	Write(ctx context.Context, rec settlePromotionStatusRecord) error
}

// settlePromotionStatusRecord is what settlePromotionStatus keeps of each ApprovePromotion response.
type settlePromotionStatusRecord struct {
	Status       string
	ResultStatus string
}

// settlePromotionStatusConcessionStand hands records to acme.concessions.v1.ConcessionStandService.
type settlePromotionStatusConcessionStand struct {
	client concessionsv1.ConcessionStandServiceClient
}

func (s settlePromotionStatusConcessionStand) Write(ctx context.Context, rec settlePromotionStatusRecord) error {
	_, err := s.client.UpdateConcessionStand(ctx, &concessionsv1.UpdateConcessionStandRequest{ConcessionStand: &concessionsv1.ConcessionStand{Code: rec.Status}})
	return err
}

// settlePromotionStatusCollectionCaseQuery sends records to acme.collections.v1.CollectionCaseQueryService.
type settlePromotionStatusCollectionCaseQuery struct {
	client collectionsv1.CollectionCaseQueryServiceClient
}

func (s settlePromotionStatusCollectionCaseQuery) Write(ctx context.Context, rec settlePromotionStatusRecord) error {
	_, err := s.client.BrowseCollectionCases(ctx, &collectionsv1.BrowseCollectionCasesRequest{Filter: &collectionsv1.BrowseCollectionCasesRequest_Filter{Region: rec.ResultStatus}, OrderBy: rec.Status})
	return err
}
