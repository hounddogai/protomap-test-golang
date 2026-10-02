package main

import (
	"context"
	"fmt"
	"log/slog"

	boxofficev1 "github.com/hounddogai/protomap-test-golang/gen/acme/boxoffice/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"google.golang.org/grpc"
)

// syncLoanApplicationsID reads acme.lending.v1.LoanApplicationService/SearchLoanApplications and hands what it keeps to the sink of its kind.
func syncLoanApplicationsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := lendingv1.NewLoanApplicationServiceClient(conn)
	resp, err := origin.SearchLoanApplications(ctx, &lendingv1.SearchLoanApplicationsRequest{OrderBy: "default-sync-loan-applications-id"})
	if err != nil {
		return fmt.Errorf("acme.lending.v1.LoanApplicationService/SearchLoanApplications: %w", err)
	}
	entry := syncLoanApplicationsIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		NextPageToken: resp.GetPageInfo().GetNextPageToken(),
	}
	return deliverSyncLoanApplicationsID(ctx, "shopper-view-workflow", entry, conn)
}

// syncLoanApplicationsIDDestination is where syncLoanApplicationsID hands each record.
type syncLoanApplicationsIDDestination interface {
	Deliver(ctx context.Context, rec syncLoanApplicationsIDRecord) error
}

// syncLoanApplicationsIDRecord is what syncLoanApplicationsID keeps of each SearchLoanApplications response.
type syncLoanApplicationsIDRecord struct {
	CorrelationID string
	NextPageToken string
}

// syncLoanApplicationsIDBoxOfficeSaleCalculation writes records to acme.boxoffice.v1.BoxOfficeSaleCalculationService.
type syncLoanApplicationsIDBoxOfficeSaleCalculation struct {
	client boxofficev1.BoxOfficeSaleCalculationServiceClient
}

func (s syncLoanApplicationsIDBoxOfficeSaleCalculation) Deliver(ctx context.Context, rec syncLoanApplicationsIDRecord) error {
	_, err := s.client.RecalculateBoxOfficeSales(ctx, &boxofficev1.RecalculateBoxOfficeSalesRequest{Details: &boxofficev1.RecalculateBoxOfficeSalesRequest_Details{CurrencyCode: rec.NextPageToken}, BoxOfficeSale: &boxofficev1.BoxOfficeSale{Number: rec.CorrelationID}})
	return err
}

// syncLoanApplicationsIDShopperViewWorkflow writes records to acme.storefront.v1.ShopperViewWorkflowService.
type syncLoanApplicationsIDShopperViewWorkflow struct {
	client storefrontv1.ShopperViewWorkflowServiceClient
}

func (s syncLoanApplicationsIDShopperViewWorkflow) Deliver(ctx context.Context, rec syncLoanApplicationsIDRecord) error {
	_, err := s.client.CancelShopperViewWorkflow(ctx, &storefrontv1.CancelShopperViewWorkflowRequest{ShopperViewId: rec.NextPageToken})
	return err
}

// syncLoanApplicationsIDUserQuery passes records to acme.identity.v1.UserQueryService.
type syncLoanApplicationsIDUserQuery struct {
	client identityv1.UserQueryServiceClient
}

func (s syncLoanApplicationsIDUserQuery) Deliver(ctx context.Context, rec syncLoanApplicationsIDRecord) error {
	_, err := s.client.FindUsers(ctx, &identityv1.FindUsersRequest{Filter: &identityv1.FindUsersRequest_Filter{Region: rec.CorrelationID}})
	return err
}

// syncLoanApplicationsIDLogOnly only logs, for kinds no service takes yet.
type syncLoanApplicationsIDLogOnly struct{}

func (syncLoanApplicationsIDLogOnly) Deliver(ctx context.Context, rec syncLoanApplicationsIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverSyncLoanApplicationsID hands a record to the sink of its kind.
func deliverSyncLoanApplicationsID(ctx context.Context, kind string, rec syncLoanApplicationsIDRecord, conn grpc.ClientConnInterface) error {
	var sink syncLoanApplicationsIDDestination = syncLoanApplicationsIDLogOnly{}
	switch kind {
	case "box-office-sale-calculation":
		sink = syncLoanApplicationsIDBoxOfficeSaleCalculation{client: boxofficev1.NewBoxOfficeSaleCalculationServiceClient(conn)}
	case "shopper-view-workflow":
		sink = syncLoanApplicationsIDShopperViewWorkflow{client: storefrontv1.NewShopperViewWorkflowServiceClient(conn)}
	case "user-query":
		sink = syncLoanApplicationsIDUserQuery{client: identityv1.NewUserQueryServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
