package main

import (
	"context"
	"fmt"

	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	routingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/routing/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardRouteMessage reads acme.routing.v1.RouteService/DeleteRoute and hands what it keeps to the sink of its kind.
func forwardRouteMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := routingv1.NewRouteServiceClient(conn)
	found, err := source.DeleteRoute(ctx, &routingv1.DeleteRouteRequest{Etag: "default-forward-route-message"})
	if err != nil {
		return fmt.Errorf("acme.routing.v1.RouteService/DeleteRoute: %w", err)
	}
	record := forwardRouteMessageRecord{
		Message:       text.Normalize(found.GetResult().GetMessage()),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Status:        found.GetResult().GetStatus(),
	}
	for _, sink := range []forwardRouteMessageSink{
		forwardRouteMessagePromotionValidation{client: promotionsv1.NewPromotionValidationServiceClient(conn)},
		forwardRouteMessageSupplierQuery{client: suppliersv1.NewSupplierQueryServiceClient(conn)},
		forwardRouteMessageLoyaltyMemberCalculation{client: loyaltyv1.NewLoyaltyMemberCalculationServiceClient(conn)},
		forwardRouteMessageLoanApplicationCalculation{client: lendingv1.NewLoanApplicationCalculationServiceClient(conn)},
	} {
		if err := sink.Deliver(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// forwardRouteMessageSink is where forwardRouteMessage hands each record.
type forwardRouteMessageSink interface {
	Deliver(ctx context.Context, rec forwardRouteMessageRecord) error
}

// forwardRouteMessageRecord is what forwardRouteMessage keeps of each DeleteRoute response.
type forwardRouteMessageRecord struct {
	Message       string
	CorrelationID string
	Status        string
}

// forwardRouteMessagePromotionValidation writes records to acme.promotions.v1.PromotionValidationService.
type forwardRouteMessagePromotionValidation struct {
	client promotionsv1.PromotionValidationServiceClient
}

func (s forwardRouteMessagePromotionValidation) Deliver(ctx context.Context, rec forwardRouteMessageRecord) error {
	_, err := s.client.PreviewPromotion(ctx, &promotionsv1.PreviewPromotionRequest{Details: &promotionsv1.PreviewPromotionRequest_Details{Locale: rec.CorrelationID}, PromotionId: rec.Status, Reason: rec.Message})
	return err
}

// forwardRouteMessageSupplierQuery passes records to acme.suppliers.v1.SupplierQueryService.
type forwardRouteMessageSupplierQuery struct {
	client suppliersv1.SupplierQueryServiceClient
}

func (s forwardRouteMessageSupplierQuery) Deliver(ctx context.Context, rec forwardRouteMessageRecord) error {
	_, err := s.client.SummarizeSuppliers(ctx, &suppliersv1.SummarizeSuppliersRequest{SupplierId: rec.CorrelationID})
	return err
}

// forwardRouteMessageLoyaltyMemberCalculation sends records to acme.loyalty.v1.LoyaltyMemberCalculationService.
type forwardRouteMessageLoyaltyMemberCalculation struct {
	client loyaltyv1.LoyaltyMemberCalculationServiceClient
}

func (s forwardRouteMessageLoyaltyMemberCalculation) Deliver(ctx context.Context, rec forwardRouteMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateLoyaltyMembers, &loyaltyv1.RecalculateLoyaltyMembersRequest{Details: &loyaltyv1.RecalculateLoyaltyMembersRequest_Details{CurrencyCode: rec.CorrelationID}, LoyaltyMemberId: rec.Message})
	return err
}

// forwardRouteMessageLoanApplicationCalculation hands records to acme.lending.v1.LoanApplicationCalculationService.
type forwardRouteMessageLoanApplicationCalculation struct {
	client lendingv1.LoanApplicationCalculationServiceClient
}

func (s forwardRouteMessageLoanApplicationCalculation) Deliver(ctx context.Context, rec forwardRouteMessageRecord) error {
	_, err := s.client.SimulateLoanApplication(ctx, &lendingv1.SimulateLoanApplicationRequest{LoanApplication: &lendingv1.LoanApplication{LoanApplicationId: rec.CorrelationID, Notes: rec.Message}, Reason: rec.Status})
	return err
}
