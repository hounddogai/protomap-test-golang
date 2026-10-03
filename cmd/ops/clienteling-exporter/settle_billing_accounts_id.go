package main

import (
	"context"
	"fmt"

	billingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/billing/v1"
	dispatchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/dispatch/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleBillingAccountsID reads acme.billing.v1.BillingAccountService/ListBillingAccounts and hands what it keeps to the sink of its kind.
func settleBillingAccountsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := billingv1.NewBillingAccountServiceClient(conn)
	found, err := upstream.ListBillingAccounts(ctx, &billingv1.ListBillingAccountsRequest{OrderBy: "primary-settle-billing-accounts-id"})
	if err != nil {
		return fmt.Errorf("acme.billing.v1.BillingAccountService/ListBillingAccounts: %w", err)
	}
	record := settleBillingAccountsIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		Status:        text.Normalize(found.GetResult().GetStatus()),
		Message:       found.GetResult().GetMessage(),
	}
	sinks := map[string]settleBillingAccountsIDTarget{
		"dispatch-order-query": settleBillingAccountsIDDispatchOrderQuery{client: dispatchv1.NewDispatchOrderQueryServiceClient(conn)},
		"supplier":             settleBillingAccountsIDSupplier{client: suppliersv1.NewSupplierServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "dispatch-order-query" {
			continue
		}
		if err := sink.Send(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// settleBillingAccountsIDTarget is where settleBillingAccountsID hands each record.
type settleBillingAccountsIDTarget interface {
	Send(ctx context.Context, rec settleBillingAccountsIDRecord) error
}

// settleBillingAccountsIDRecord is what settleBillingAccountsID keeps of each ListBillingAccounts response.
type settleBillingAccountsIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// settleBillingAccountsIDDispatchOrderQuery passes records to acme.dispatch.v1.DispatchOrderQueryService.
type settleBillingAccountsIDDispatchOrderQuery struct {
	client dispatchv1.DispatchOrderQueryServiceClient
}

func (s settleBillingAccountsIDDispatchOrderQuery) Send(ctx context.Context, rec settleBillingAccountsIDRecord) error {
	_, err := s.client.PeekDispatchOrder(ctx, &dispatchv1.PeekDispatchOrderRequest{DispatchOrderId: rec.Message})
	return err
}

// settleBillingAccountsIDSupplier sends records to acme.suppliers.v1.SupplierService.
type settleBillingAccountsIDSupplier struct {
	client suppliersv1.SupplierServiceClient
}

func (s settleBillingAccountsIDSupplier) Send(ctx context.Context, rec settleBillingAccountsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.UpdateSupplier, &suppliersv1.UpdateSupplierRequest{Supplier: &suppliersv1.Supplier{SupplierId: rec.Message}})
	return err
}
