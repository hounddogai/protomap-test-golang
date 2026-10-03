package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffCartsStatus reads acme.cart.v1.CartService/SearchCarts and hands what it keeps to the sink of its kind.
func handOffCartsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := cartv1.NewCartServiceClient(conn)
	got, err := upstream.SearchCarts(ctx, &cartv1.SearchCartsRequest{OrderBy: "live-hand-off-carts-status"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.CartService/SearchCarts: %w", err)
	}
	record := handOffCartsStatusRecord{
		Status:        text.Normalize(got.GetResult().GetStatus()),
		Message:       got.GetResult().GetMessage(),
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	return actOnHandOffCartsStatus(ctx, "household-query", record, conn)
}

// handOffCartsStatusWriter is where handOffCartsStatus hands each record.
type handOffCartsStatusWriter interface {
	Deliver(ctx context.Context, rec handOffCartsStatusRecord) error
}

// handOffCartsStatusRecord is what handOffCartsStatus keeps of each SearchCarts response.
type handOffCartsStatusRecord struct {
	Status        string
	Message       string
	NextPageToken string
	CorrelationID string
}

// handOffCartsStatusHouseholdQuery writes records to acme.customers.v1.HouseholdQueryService.
type handOffCartsStatusHouseholdQuery struct {
	client customersv1.HouseholdQueryServiceClient
}

func (s handOffCartsStatusHouseholdQuery) Deliver(ctx context.Context, rec handOffCartsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekHousehold, &customersv1.PeekHouseholdRequest{HouseholdId: rec.NextPageToken})
	return err
}

// handOffCartsStatusPaymentInstrumentLifecycle passes records to acme.payments.v1.PaymentInstrumentLifecycleService.
type handOffCartsStatusPaymentInstrumentLifecycle struct {
	client paymentsv1.PaymentInstrumentLifecycleServiceClient
}

func (s handOffCartsStatusPaymentInstrumentLifecycle) Deliver(ctx context.Context, rec handOffCartsStatusRecord) error {
	_, err := s.client.SchedulePaymentInstrumentExpiry(ctx, &paymentsv1.SchedulePaymentInstrumentExpiryRequest{PaymentInstrument: &paymentsv1.PaymentInstrument{CurrencyCode: rec.Message}, Details: &paymentsv1.SchedulePaymentInstrumentExpiryRequest_Details{InitiatedBy: rec.NextPageToken}})
	return err
}

// actOnHandOffCartsStatus runs the action registered for kind.
func actOnHandOffCartsStatus(ctx context.Context, kind string, rec handOffCartsStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"household-query": func(ctx context.Context) error {
			return handOffCartsStatusHouseholdQuery{client: customersv1.NewHouseholdQueryServiceClient(conn)}.Deliver(ctx, rec)
		},
		"payment-instrument-lifecycle": func(ctx context.Context) error {
			return handOffCartsStatusPaymentInstrumentLifecycle{client: paymentsv1.NewPaymentInstrumentLifecycleServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
