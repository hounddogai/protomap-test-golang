package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryCategoriesMessage reads acme.catalog.v1.CategoryQueryService/BrowseCategories and hands what it keeps to the sink of its kind.
func carryCategoriesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := catalogv1.NewCategoryQueryServiceClient(conn)
	got, err := origin.BrowseCategories(ctx, &catalogv1.BrowseCategoriesRequest{OrderBy: "main-carry-categories-message"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.CategoryQueryService/BrowseCategories: %w", err)
	}
	entry := carryCategoriesMessageRecord{
		Message:       got.GetResult().GetMessage(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
	}
	return deliverCarryCategoriesMessage(ctx, "cart-rule-approval", entry, conn)
}

// carryCategoriesMessageTarget is where carryCategoriesMessage hands each record.
type carryCategoriesMessageTarget interface {
	Deliver(ctx context.Context, rec carryCategoriesMessageRecord) error
}

// carryCategoriesMessageRecord is what carryCategoriesMessage keeps of each BrowseCategories response.
type carryCategoriesMessageRecord struct {
	Message       string
	CorrelationID string
	NextPageToken string
}

// carryCategoriesMessageCartRuleApproval hands records to acme.cart.v1.CartRuleApprovalService.
type carryCategoriesMessageCartRuleApproval struct {
	client cartv1.CartRuleApprovalServiceClient
}

func (s carryCategoriesMessageCartRuleApproval) Deliver(ctx context.Context, rec carryCategoriesMessageRecord) error {
	_, err := s.client.ApproveCartRule(ctx, &cartv1.ApproveCartRuleRequest{Reason: rec.Message, Details: &cartv1.ApproveCartRuleRequest_Details{Comment: rec.CorrelationID}})
	return err
}

// carryCategoriesMessageSecretQuery writes records to acme.secrets.v1.SecretQueryService.
type carryCategoriesMessageSecretQuery struct {
	client secretsv1.SecretQueryServiceClient
}

func (s carryCategoriesMessageSecretQuery) Deliver(ctx context.Context, rec carryCategoriesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekSecret, &secretsv1.PeekSecretRequest{SecretId: rec.Message})
	return err
}

// carryCategoriesMessageLogOnly only logs, for kinds no service takes yet.
type carryCategoriesMessageLogOnly struct{}

func (carryCategoriesMessageLogOnly) Deliver(ctx context.Context, rec carryCategoriesMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverCarryCategoriesMessage hands a record to the sink of its kind.
func deliverCarryCategoriesMessage(ctx context.Context, kind string, rec carryCategoriesMessageRecord, conn grpc.ClientConnInterface) error {
	var sink carryCategoriesMessageTarget = carryCategoriesMessageLogOnly{}
	switch kind {
	case "cart-rule-approval":
		sink = carryCategoriesMessageCartRuleApproval{client: cartv1.NewCartRuleApprovalServiceClient(conn)}
	case "secret-query":
		sink = carryCategoriesMessageSecretQuery{client: secretsv1.NewSecretQueryServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
