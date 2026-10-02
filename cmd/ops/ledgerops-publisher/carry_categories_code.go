package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	ratelimitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ratelimiting/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryCategoriesCode reads acme.catalog.v1.CategoryCalculationService/RecalculateCategories and hands what it keeps to the sink of its kind.
func carryCategoriesCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewCategoryCalculationServiceClient(conn)
	found, err := reader.RecalculateCategories(ctx, &catalogv1.RecalculateCategoriesRequest{Reason: "default-carry-categories-code"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.CategoryCalculationService/RecalculateCategories: %w", err)
	}
	entry := carryCategoriesCodeRecord{
		CurrencyCode: found.GetBreakdown().GetCurrencyCode(),
		Message:      found.GetResult().GetMessage(),
		CategoryID:   found.GetCategory().GetCategoryId(),
	}
	sinks := []carryCategoriesCodeWriter{
		carryCategoriesCodeSellerWorkflow{client: sellersv1.NewSellerWorkflowServiceClient(conn)},
		carryCategoriesCodeRateLimitQuery{client: ratelimitingv1.NewRateLimitQueryServiceClient(conn)},
		carryCategoriesCodePaymentValidation{client: paymentsv1.NewPaymentValidationServiceClient(conn)},
	}
	return sinks[1].Deliver(ctx, entry)
}

// carryCategoriesCodeWriter is where carryCategoriesCode hands each record.
type carryCategoriesCodeWriter interface {
	Deliver(ctx context.Context, rec carryCategoriesCodeRecord) error
}

// carryCategoriesCodeRecord is what carryCategoriesCode keeps of each RecalculateCategories response.
type carryCategoriesCodeRecord struct {
	CurrencyCode string
	Message      string
	CategoryID   string
}

// carryCategoriesCodeSellerWorkflow sends records to acme.sellers.v1.SellerWorkflowService.
type carryCategoriesCodeSellerWorkflow struct {
	client sellersv1.SellerWorkflowServiceClient
}

func (s carryCategoriesCodeSellerWorkflow) Deliver(ctx context.Context, rec carryCategoriesCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListSellerWorkflows, &sellersv1.ListSellerWorkflowsRequest{Filter: &sellersv1.ListSellerWorkflowsRequest_Filter{OwnerId: rec.CurrencyCode}})
	return err
}

// carryCategoriesCodeRateLimitQuery sends records to acme.ratelimiting.v1.RateLimitQueryService.
type carryCategoriesCodeRateLimitQuery struct {
	client ratelimitingv1.RateLimitQueryServiceClient
}

func (s carryCategoriesCodeRateLimitQuery) Deliver(ctx context.Context, rec carryCategoriesCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupRateLimit, &ratelimitingv1.LookupRateLimitRequest{RateLimitId: rec.CurrencyCode})
	return err
}

// carryCategoriesCodePaymentValidation passes records to acme.payments.v1.PaymentValidationService.
type carryCategoriesCodePaymentValidation struct {
	client paymentsv1.PaymentValidationServiceClient
}

func (s carryCategoriesCodePaymentValidation) Deliver(ctx context.Context, rec carryCategoriesCodeRecord) error {
	_, err := s.client.PreviewPayment(ctx, &paymentsv1.PreviewPaymentRequest{Payment: &paymentsv1.Payment{Notes: rec.Message, PaymentId: rec.CurrencyCode}})
	return err
}
