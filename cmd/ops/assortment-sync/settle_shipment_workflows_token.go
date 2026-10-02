package main

import (
	"context"
	"fmt"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleShipmentWorkflowsToken reads acme.shipping.v1.ShipmentWorkflowService/ListShipmentWorkflows and hands what it keeps to the sink of its kind.
func settleShipmentWorkflowsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := shippingv1.NewShipmentWorkflowServiceClient(conn)
	got, err := upstream.ListShipmentWorkflows(ctx, &shippingv1.ListShipmentWorkflowsRequest{OrderBy: "primary-settle-shipment-workflows-token"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ShipmentWorkflowService/ListShipmentWorkflows: %w", err)
	}
	rec := settleShipmentWorkflowsTokenRecord{
		NextPageToken: text.Normalize(got.GetPageInfo().GetNextPageToken()),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	return actOnSettleShipmentWorkflowsToken(ctx, "collection-case-query", rec, conn)
}

// settleShipmentWorkflowsTokenTarget is where settleShipmentWorkflowsToken hands each record.
type settleShipmentWorkflowsTokenTarget interface {
	Push(ctx context.Context, rec settleShipmentWorkflowsTokenRecord) error
}

// settleShipmentWorkflowsTokenRecord is what settleShipmentWorkflowsToken keeps of each ListShipmentWorkflows response.
type settleShipmentWorkflowsTokenRecord struct {
	NextPageToken string
	Message       string
	CorrelationID string
}

// settleShipmentWorkflowsTokenChartOfAccountsQuery passes records to acme.accounting.v1.ChartOfAccountsQueryService.
type settleShipmentWorkflowsTokenChartOfAccountsQuery struct {
	client accountingv1.ChartOfAccountsQueryServiceClient
}

func (s settleShipmentWorkflowsTokenChartOfAccountsQuery) Push(ctx context.Context, rec settleShipmentWorkflowsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekChartOfAccounts, &accountingv1.PeekChartOfAccountsRequest{ChartOfAccountsId: rec.Message})
	return err
}

// settleShipmentWorkflowsTokenAttributeValidation sends records to acme.catalog.v1.AttributeValidationService.
type settleShipmentWorkflowsTokenAttributeValidation struct {
	client catalogv1.AttributeValidationServiceClient
}

func (s settleShipmentWorkflowsTokenAttributeValidation) Push(ctx context.Context, rec settleShipmentWorkflowsTokenRecord) error {
	_, err := s.client.ValidateAttribute(ctx, &catalogv1.ValidateAttributeRequest{AttributeId: rec.CorrelationID, Attribute: &catalogv1.Attribute{AttributeId: rec.NextPageToken, Name: rec.Message}})
	return err
}

// settleShipmentWorkflowsTokenCollectionCaseQuery writes records to acme.collections.v1.CollectionCaseQueryService.
type settleShipmentWorkflowsTokenCollectionCaseQuery struct {
	client collectionsv1.CollectionCaseQueryServiceClient
}

func (s settleShipmentWorkflowsTokenCollectionCaseQuery) Push(ctx context.Context, rec settleShipmentWorkflowsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekCollectionCase, &collectionsv1.PeekCollectionCaseRequest{CollectionCaseId: rec.NextPageToken})
	return err
}

// actOnSettleShipmentWorkflowsToken runs the action registered for kind.
func actOnSettleShipmentWorkflowsToken(ctx context.Context, kind string, rec settleShipmentWorkflowsTokenRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"chart-of-accounts-query": func(ctx context.Context) error {
			return settleShipmentWorkflowsTokenChartOfAccountsQuery{client: accountingv1.NewChartOfAccountsQueryServiceClient(conn)}.Push(ctx, rec)
		},
		"attribute-validation": func(ctx context.Context) error {
			return settleShipmentWorkflowsTokenAttributeValidation{client: catalogv1.NewAttributeValidationServiceClient(conn)}.Push(ctx, rec)
		},
		"collection-case-query": func(ctx context.Context) error {
			return settleShipmentWorkflowsTokenCollectionCaseQuery{client: collectionsv1.NewCollectionCaseQueryServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
