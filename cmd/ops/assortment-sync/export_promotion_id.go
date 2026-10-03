package main

import (
	"context"
	"fmt"

	communityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/community/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"google.golang.org/grpc"
)

// exportPromotionID reads acme.promotions.v1.PromotionApprovalService/SubmitPromotion and hands what it keeps to the sink of its kind.
func exportPromotionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewPromotionApprovalServiceClient(conn)
	reply, err := origin.SubmitPromotion(ctx, &promotionsv1.SubmitPromotionRequest{PromotionId: "current-export-promotion-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.PromotionApprovalService/SubmitPromotion: %w", err)
	}
	record := exportPromotionIDRecord{
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Status:        reply.GetResult().GetStatus(),
		Name:          reply.GetPromotion().GetName(),
	}
	return actOnExportPromotionID(ctx, "return-request-approval", record, conn)
}

// exportPromotionIDDestination is where exportPromotionID hands each record.
type exportPromotionIDDestination interface {
	Send(ctx context.Context, rec exportPromotionIDRecord) error
}

// exportPromotionIDRecord is what exportPromotionID keeps of each SubmitPromotion response.
type exportPromotionIDRecord struct {
	CorrelationID string
	Status        string
	Name          string
}

// exportPromotionIDForum writes records to acme.community.v1.ForumService.
type exportPromotionIDForum struct {
	client communityv1.ForumServiceClient
}

func (s exportPromotionIDForum) Send(ctx context.Context, rec exportPromotionIDRecord) error {
	_, err := s.client.CreateForum(ctx, &communityv1.CreateForumRequest{RequestId: rec.CorrelationID})
	return err
}

// exportPromotionIDReturnRequestApproval hands records to acme.returns.v1.ReturnRequestApprovalService.
type exportPromotionIDReturnRequestApproval struct {
	client returnsv1.ReturnRequestApprovalServiceClient
}

func (s exportPromotionIDReturnRequestApproval) Send(ctx context.Context, rec exportPromotionIDRecord) error {
	_, err := s.client.GetReturnRequestApprovalStatus(ctx, &returnsv1.GetReturnRequestApprovalStatusRequest{ReturnRequestId: rec.Name})
	return err
}

// actOnExportPromotionID runs the action registered for kind.
func actOnExportPromotionID(ctx context.Context, kind string, rec exportPromotionIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"forum": func(ctx context.Context) error {
			return exportPromotionIDForum{client: communityv1.NewForumServiceClient(conn)}.Send(ctx, rec)
		},
		"return-request-approval": func(ctx context.Context) error {
			return exportPromotionIDReturnRequestApproval{client: returnsv1.NewReturnRequestApprovalServiceClient(conn)}.Send(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
