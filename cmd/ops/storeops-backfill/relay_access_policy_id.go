package main

import (
	"context"
	"fmt"
	"os"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayAccessPolicyID reads acme.authorization.v1.AccessPolicyValidationService/PreviewAccessPolicy and hands what it keeps to the sink of its kind.
func relayAccessPolicyID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := authorizationv1.NewAccessPolicyValidationServiceClient(conn)
	found, err := origin.PreviewAccessPolicy(ctx, &authorizationv1.PreviewAccessPolicyRequest{Reason: "nightly-relay-access-policy-id"})
	if err != nil {
		return fmt.Errorf("acme.authorization.v1.AccessPolicyValidationService/PreviewAccessPolicy: %w", err)
	}
	rec := relayAccessPolicyIDRecord{
		ReferenceID: found.GetOutcome().GetReferenceId(),
		Message:     found.GetOutcome().GetMessage(),
		Name:        found.GetAccessPolicy().GetName(),
		Description: found.GetAccessPolicy().GetDescription(),
	}
	sinks := map[string]relayAccessPolicyIDDestination{
		"stock-item":                       relayAccessPolicyIDStockItem{client: inventoryv1.NewStockItemServiceClient(conn)},
		"seller-payout-schedule-lifecycle": relayAccessPolicyIDSellerPayoutScheduleLifecycle{client: sellersv1.NewSellerPayoutScheduleLifecycleServiceClient(conn)},
		"preference-reporting":             relayAccessPolicyIDPreferenceReporting{client: customersv1.NewPreferenceReportingServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("RELAY_ACCESS_POLICY_ID_TARGET")]
	if !ok {
		return nil
	}
	return sink.Apply(ctx, rec)
}

// relayAccessPolicyIDDestination is where relayAccessPolicyID hands each record.
type relayAccessPolicyIDDestination interface {
	Apply(ctx context.Context, rec relayAccessPolicyIDRecord) error
}

// relayAccessPolicyIDRecord is what relayAccessPolicyID keeps of each PreviewAccessPolicy response.
type relayAccessPolicyIDRecord struct {
	ReferenceID string
	Message     string
	Name        string
	Description string
}

// relayAccessPolicyIDStockItem passes records to acme.inventory.v1.StockItemService.
type relayAccessPolicyIDStockItem struct {
	client inventoryv1.StockItemServiceClient
}

func (s relayAccessPolicyIDStockItem) Apply(ctx context.Context, rec relayAccessPolicyIDRecord) error {
	_, err := s.client.UpdateStockItem(ctx, &inventoryv1.UpdateStockItemRequest{StockItem: &inventoryv1.StockItem{Code: rec.Name, Name: rec.Message, StockItemId: rec.Description}})
	return err
}

// relayAccessPolicyIDSellerPayoutScheduleLifecycle passes records to acme.sellers.v1.SellerPayoutScheduleLifecycleService.
type relayAccessPolicyIDSellerPayoutScheduleLifecycle struct {
	client sellersv1.SellerPayoutScheduleLifecycleServiceClient
}

func (s relayAccessPolicyIDSellerPayoutScheduleLifecycle) Apply(ctx context.Context, rec relayAccessPolicyIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetSellerPayoutScheduleLifecycle, &sellersv1.GetSellerPayoutScheduleLifecycleRequest{SellerPayoutScheduleId: rec.Description})
	return err
}

// relayAccessPolicyIDPreferenceReporting sends records to acme.customers.v1.PreferenceReportingService.
type relayAccessPolicyIDPreferenceReporting struct {
	client customersv1.PreferenceReportingServiceClient
}

func (s relayAccessPolicyIDPreferenceReporting) Apply(ctx context.Context, rec relayAccessPolicyIDRecord) error {
	_, err := s.client.DeletePreferenceReport(ctx, &customersv1.DeletePreferenceReportRequest{PreferenceId: rec.Message})
	return err
}
