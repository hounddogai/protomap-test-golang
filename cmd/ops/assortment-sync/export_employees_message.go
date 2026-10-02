package main

import (
	"context"
	"fmt"
	"log/slog"

	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	employeesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employees/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportEmployeesMessage reads acme.employees.v1.EmployeeQueryService/SummarizeEmployees and hands what it keeps to the sink of its kind.
func exportEmployeesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := employeesv1.NewEmployeeQueryServiceClient(conn)
	found, err := source.SummarizeEmployees(ctx, &employeesv1.SummarizeEmployeesRequest{EmployeeId: "primary-export-employees-message"})
	if err != nil {
		return fmt.Errorf("acme.employees.v1.EmployeeQueryService/SummarizeEmployees: %w", err)
	}
	rec := exportEmployeesMessageRecord{
		Message:       found.GetResult().GetMessage(),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	return dispatchExportEmployeesMessage(ctx, "payout-approval", rec, conn)
}

// exportEmployeesMessageWriter is where exportEmployeesMessage hands each record.
type exportEmployeesMessageWriter interface {
	Push(ctx context.Context, rec exportEmployeesMessageRecord) error
}

// exportEmployeesMessageRecord is what exportEmployeesMessage keeps of each SummarizeEmployees response.
type exportEmployeesMessageRecord struct {
	Message       string
	CorrelationID string
}

// exportEmployeesMessagePayoutApproval passes records to acme.payments.v1.PayoutApprovalService.
type exportEmployeesMessagePayoutApproval struct {
	client paymentsv1.PayoutApprovalServiceClient
}

func (s exportEmployeesMessagePayoutApproval) Push(ctx context.Context, rec exportEmployeesMessageRecord) error {
	_, err := s.client.ApprovePayout(ctx, &paymentsv1.ApprovePayoutRequest{PayoutId: rec.CorrelationID})
	return err
}

// exportEmployeesMessageShopperViewNotification hands records to acme.storefront.v1.ShopperViewNotificationService.
type exportEmployeesMessageShopperViewNotification struct {
	client storefrontv1.ShopperViewNotificationServiceClient
}

func (s exportEmployeesMessageShopperViewNotification) Push(ctx context.Context, rec exportEmployeesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubscribeShopperViewUpdates, &storefrontv1.SubscribeShopperViewUpdatesRequest{Details: &storefrontv1.SubscribeShopperViewUpdatesRequest_Details{TemplateId: rec.CorrelationID, Channel: rec.Message}})
	return err
}

// exportEmployeesMessageCollectionCase passes records to acme.collections.v1.CollectionCaseService.
type exportEmployeesMessageCollectionCase struct {
	client collectionsv1.CollectionCaseServiceClient
}

func (s exportEmployeesMessageCollectionCase) Push(ctx context.Context, rec exportEmployeesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateCollectionCase, &collectionsv1.CreateCollectionCaseRequest{CollectionCase: &collectionsv1.CollectionCase{Subject: rec.CorrelationID, CollectionCaseId: rec.Message}})
	return err
}

// exportEmployeesMessageLogOnly only logs, for kinds no service takes yet.
type exportEmployeesMessageLogOnly struct{}

func (exportEmployeesMessageLogOnly) Push(ctx context.Context, rec exportEmployeesMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchExportEmployeesMessage picks the writer of a kind and runs it.
func dispatchExportEmployeesMessage(ctx context.Context, kind string, rec exportEmployeesMessageRecord, conn grpc.ClientConnInterface) error {
	write := exportEmployeesMessageLogOnly{}.Push
	switch kind {
	case "payout-approval":
		write = exportEmployeesMessagePayoutApproval{client: paymentsv1.NewPayoutApprovalServiceClient(conn)}.Push
	case "shopper-view-notification":
		write = exportEmployeesMessageShopperViewNotification{client: storefrontv1.NewShopperViewNotificationServiceClient(conn)}.Push
	case "collection-case":
		write = exportEmployeesMessageCollectionCase{client: collectionsv1.NewCollectionCaseServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
