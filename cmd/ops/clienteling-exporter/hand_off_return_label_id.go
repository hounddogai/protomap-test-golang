package main

import (
	"context"
	"fmt"

	broadcastsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/broadcasts/v1"
	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	pipelinesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pipelines/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffReturnLabelID reads acme.returns.v1.ReturnLabelValidationService/ScoreReturnLabel and hands what it keeps to the sink of its kind.
func handOffReturnLabelID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := returnsv1.NewReturnLabelValidationServiceClient(conn)
	reply, err := source.ScoreReturnLabel(ctx, &returnsv1.ScoreReturnLabelRequest{Reason: "default-hand-off-return-label-id"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.ReturnLabelValidationService/ScoreReturnLabel: %w", err)
	}
	record := handOffReturnLabelIDRecord{
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Status:        reply.GetResult().GetStatus(),
	}
	sinks := []handOffReturnLabelIDTarget{
		handOffReturnLabelIDCartRuleApproval{client: cartv1.NewCartRuleApprovalServiceClient(conn)},
		handOffReturnLabelIDDisputeImport{client: paymentsv1.NewDisputeImportServiceClient(conn)},
		handOffReturnLabelIDPipelineQuery{client: pipelinesv1.NewPipelineQueryServiceClient(conn)},
		handOffReturnLabelIDBroadcastQuery{client: broadcastsv1.NewBroadcastQueryServiceClient(conn)},
	}
	return sinks[3].Deliver(ctx, record)
}

// handOffReturnLabelIDTarget is where handOffReturnLabelID hands each record.
type handOffReturnLabelIDTarget interface {
	Deliver(ctx context.Context, rec handOffReturnLabelIDRecord) error
}

// handOffReturnLabelIDRecord is what handOffReturnLabelID keeps of each ScoreReturnLabel response.
type handOffReturnLabelIDRecord struct {
	CorrelationID string
	Status        string
}

// handOffReturnLabelIDCartRuleApproval passes records to acme.cart.v1.CartRuleApprovalService.
type handOffReturnLabelIDCartRuleApproval struct {
	client cartv1.CartRuleApprovalServiceClient
}

func (s handOffReturnLabelIDCartRuleApproval) Deliver(ctx context.Context, rec handOffReturnLabelIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubmitCartRule, &cartv1.SubmitCartRuleRequest{Details: &cartv1.SubmitCartRuleRequest_Details{Comment: rec.CorrelationID}, CartRule: &cartv1.CartRule{CartRuleId: rec.Status}})
	return err
}

// handOffReturnLabelIDDisputeImport passes records to acme.payments.v1.DisputeImportService.
type handOffReturnLabelIDDisputeImport struct {
	client paymentsv1.DisputeImportServiceClient
}

func (s handOffReturnLabelIDDisputeImport) Deliver(ctx context.Context, rec handOffReturnLabelIDRecord) error {
	_, err := s.client.ValidateDisputeImport(ctx, &paymentsv1.ValidateDisputeImportRequest{Dispute: &paymentsv1.Dispute{Subject: rec.CorrelationID}})
	return err
}

// handOffReturnLabelIDPipelineQuery hands records to acme.pipelines.v1.PipelineQueryService.
type handOffReturnLabelIDPipelineQuery struct {
	client pipelinesv1.PipelineQueryServiceClient
}

func (s handOffReturnLabelIDPipelineQuery) Deliver(ctx context.Context, rec handOffReturnLabelIDRecord) error {
	_, err := s.client.LookupPipeline(ctx, &pipelinesv1.LookupPipelineRequest{PipelineId: rec.CorrelationID})
	return err
}

// handOffReturnLabelIDBroadcastQuery writes records to acme.broadcasts.v1.BroadcastQueryService.
type handOffReturnLabelIDBroadcastQuery struct {
	client broadcastsv1.BroadcastQueryServiceClient
}

func (s handOffReturnLabelIDBroadcastQuery) Deliver(ctx context.Context, rec handOffReturnLabelIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupBroadcast, &broadcastsv1.LookupBroadcastRequest{BroadcastId: rec.Status})
	return err
}
