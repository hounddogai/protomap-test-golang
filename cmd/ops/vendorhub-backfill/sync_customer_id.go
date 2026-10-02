package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	modelregistryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/modelregistry/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncCustomerID reads acme.customers.v1.CustomerLifecycleService/TerminateCustomer and hands what it keeps to the sink of its kind.
func syncCustomerID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := customersv1.NewCustomerLifecycleServiceClient(conn)
	got, err := upstream.TerminateCustomer(ctx, &customersv1.TerminateCustomerRequest{CustomerId: "current-sync-customer-id"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.CustomerLifecycleService/TerminateCustomer: %w", err)
	}
	record := syncCustomerIDRecord{
		CustomerID:    got.GetCustomer().GetCustomerId(),
		Message:       got.GetOutcome().GetMessage(),
		CorrelationID: got.GetResult().GetCorrelationId(),
		ReferenceID:   got.GetOutcome().GetReferenceId(),
	}
	return actOnSyncCustomerID(ctx, "subscription-plan-workflow", record, conn)
}

// syncCustomerIDSink is where syncCustomerID hands each record.
type syncCustomerIDSink interface {
	Deliver(ctx context.Context, rec syncCustomerIDRecord) error
}

// syncCustomerIDRecord is what syncCustomerID keeps of each TerminateCustomer response.
type syncCustomerIDRecord struct {
	CustomerID    string
	Message       string
	CorrelationID string
	ReferenceID   string
}

// syncCustomerIDRegisteredModelQuery writes records to acme.modelregistry.v1.RegisteredModelQueryService.
type syncCustomerIDRegisteredModelQuery struct {
	client modelregistryv1.RegisteredModelQueryServiceClient
}

func (s syncCustomerIDRegisteredModelQuery) Deliver(ctx context.Context, rec syncCustomerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindRegisteredModels, &modelregistryv1.FindRegisteredModelsRequest{Filter: &modelregistryv1.FindRegisteredModelsRequest_Filter{OwnerId: rec.Message, Query: rec.CustomerID}})
	return err
}

// syncCustomerIDPaymentQuery writes records to acme.payments.v1.PaymentQueryService.
type syncCustomerIDPaymentQuery struct {
	client paymentsv1.PaymentQueryServiceClient
}

func (s syncCustomerIDPaymentQuery) Deliver(ctx context.Context, rec syncCustomerIDRecord) error {
	_, err := s.client.SuggestPayments(ctx, &paymentsv1.SuggestPaymentsRequest{Filter: &paymentsv1.SuggestPaymentsRequest_Filter{Query: rec.ReferenceID}, Page: &commonv1.PageRequest{PageToken: rec.Message}, OrderBy: rec.CustomerID})
	return err
}

// syncCustomerIDSubscriptionPlanWorkflow writes records to acme.subscriptions.v1.SubscriptionPlanWorkflowService.
type syncCustomerIDSubscriptionPlanWorkflow struct {
	client subscriptionsv1.SubscriptionPlanWorkflowServiceClient
}

func (s syncCustomerIDSubscriptionPlanWorkflow) Deliver(ctx context.Context, rec syncCustomerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PauseSubscriptionPlanWorkflow, &subscriptionsv1.PauseSubscriptionPlanWorkflowRequest{SubscriptionPlan: &subscriptionsv1.SubscriptionPlan{Name: rec.CustomerID}})
	return err
}

// syncCustomerIDHouseholdWorkflow passes records to acme.customers.v1.HouseholdWorkflowService.
type syncCustomerIDHouseholdWorkflow struct {
	client customersv1.HouseholdWorkflowServiceClient
}

func (s syncCustomerIDHouseholdWorkflow) Deliver(ctx context.Context, rec syncCustomerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PauseHouseholdWorkflow, &customersv1.PauseHouseholdWorkflowRequest{Household: &customersv1.Household{Name: rec.Message}})
	return err
}

// actOnSyncCustomerID runs the action registered for kind.
func actOnSyncCustomerID(ctx context.Context, kind string, rec syncCustomerIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"registered-model-query": func(ctx context.Context) error {
			return syncCustomerIDRegisteredModelQuery{client: modelregistryv1.NewRegisteredModelQueryServiceClient(conn)}.Deliver(ctx, rec)
		},
		"payment-query": func(ctx context.Context) error {
			return syncCustomerIDPaymentQuery{client: paymentsv1.NewPaymentQueryServiceClient(conn)}.Deliver(ctx, rec)
		},
		"subscription-plan-workflow": func(ctx context.Context) error {
			return syncCustomerIDSubscriptionPlanWorkflow{client: subscriptionsv1.NewSubscriptionPlanWorkflowServiceClient(conn)}.Deliver(ctx, rec)
		},
		"household-workflow": func(ctx context.Context) error {
			return syncCustomerIDHouseholdWorkflow{client: customersv1.NewHouseholdWorkflowServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
