package main

import (
	"context"
	"fmt"
	"log/slog"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	"google.golang.org/grpc"
)

// relayChartOfAccountsName reads acme.accounting.v1.ChartOfAccountsService/CreateChartOfAccounts and hands what it keeps to the sink of its kind.
func relayChartOfAccountsName(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := accountingv1.NewChartOfAccountsServiceClient(conn)
	got, err := origin.CreateChartOfAccounts(ctx, &accountingv1.CreateChartOfAccountsRequest{RequestId: "current-relay-chart-of-accounts-name"})
	if err != nil {
		return fmt.Errorf("acme.accounting.v1.ChartOfAccountsService/CreateChartOfAccounts: %w", err)
	}
	rec := relayChartOfAccountsNameRecord{
		Name:              got.GetChartOfAccounts().GetName(),
		ChartOfAccountsID: got.GetChartOfAccounts().GetChartOfAccountsId(),
		Message:           got.GetResult().GetMessage(),
	}
	return deliverRelayChartOfAccountsName(ctx, "preference-sync", rec, conn)
}

// relayChartOfAccountsNameTarget is where relayChartOfAccountsName hands each record.
type relayChartOfAccountsNameTarget interface {
	Forward(ctx context.Context, rec relayChartOfAccountsNameRecord) error
}

// relayChartOfAccountsNameRecord is what relayChartOfAccountsName keeps of each CreateChartOfAccounts response.
type relayChartOfAccountsNameRecord struct {
	Name              string
	ChartOfAccountsID string
	Message           string
}

// relayChartOfAccountsNameUserValidation hands records to acme.identity.v1.UserValidationService.
type relayChartOfAccountsNameUserValidation struct {
	client identityv1.UserValidationServiceClient
}

func (s relayChartOfAccountsNameUserValidation) Forward(ctx context.Context, rec relayChartOfAccountsNameRecord) error {
	_, err := s.client.LintUsers(ctx, &identityv1.LintUsersRequest{UserId: rec.Name, User: &identityv1.User{UserId: rec.Message}, Reason: rec.ChartOfAccountsID})
	return err
}

// relayChartOfAccountsNameBrandApproval hands records to acme.catalog.v1.BrandApprovalService.
type relayChartOfAccountsNameBrandApproval struct {
	client catalogv1.BrandApprovalServiceClient
}

func (s relayChartOfAccountsNameBrandApproval) Forward(ctx context.Context, rec relayChartOfAccountsNameRecord) error {
	_, err := s.client.CommentBrandApproval(ctx, &catalogv1.CommentBrandApprovalRequest{Brand: &catalogv1.Brand{BrandId: rec.Name}, Details: &catalogv1.CommentBrandApprovalRequest_Details{Comment: rec.Message}})
	return err
}

// relayChartOfAccountsNamePreferenceSync passes records to acme.customers.v1.PreferenceSyncService.
type relayChartOfAccountsNamePreferenceSync struct {
	client customersv1.PreferenceSyncServiceClient
}

func (s relayChartOfAccountsNamePreferenceSync) Forward(ctx context.Context, rec relayChartOfAccountsNameRecord) error {
	_, err := s.client.ResolvePreferenceConflict(ctx, &customersv1.ResolvePreferenceConflictRequest{Preference: &customersv1.Preference{Description: rec.Message}})
	return err
}

// relayChartOfAccountsNameLogOnly only logs, for kinds no service takes yet.
type relayChartOfAccountsNameLogOnly struct{}

func (relayChartOfAccountsNameLogOnly) Forward(ctx context.Context, rec relayChartOfAccountsNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// deliverRelayChartOfAccountsName hands a record to the sink of its kind.
func deliverRelayChartOfAccountsName(ctx context.Context, kind string, rec relayChartOfAccountsNameRecord, conn grpc.ClientConnInterface) error {
	var sink relayChartOfAccountsNameTarget = relayChartOfAccountsNameLogOnly{}
	switch kind {
	case "user-validation":
		sink = relayChartOfAccountsNameUserValidation{client: identityv1.NewUserValidationServiceClient(conn)}
	case "brand-approval":
		sink = relayChartOfAccountsNameBrandApproval{client: catalogv1.NewBrandApprovalServiceClient(conn)}
	case "preference-sync":
		sink = relayChartOfAccountsNamePreferenceSync{client: customersv1.NewPreferenceSyncServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
