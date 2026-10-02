package main

import (
	"context"
	"fmt"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateChartOfAccountsMessage reads acme.accounting.v1.ChartOfAccountsService/GetChartOfAccounts and hands what it keeps to acme.audiences.v1.AudienceService.
func propagateChartOfAccountsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := accountingv1.NewChartOfAccountsServiceClient(conn)
	found, err := source.GetChartOfAccounts(ctx, &accountingv1.GetChartOfAccountsRequest{ChartOfAccountsId: "live-propagate-chart-of-accounts-message"})
	if err != nil {
		return fmt.Errorf("acme.accounting.v1.ChartOfAccountsService/GetChartOfAccounts: %w", err)
	}
	record := propagateChartOfAccountsMessageRecord{
		Message: found.GetResult().GetMessage(),
		Name:    found.GetChartOfAccounts().GetName(),
	}
	return propagateChartOfAccountsMessageAudience{client: audiencesv1.NewAudienceServiceClient(conn)}.Push(ctx, record)
}

// propagateChartOfAccountsMessageRecord is what propagateChartOfAccountsMessage keeps of each GetChartOfAccounts response.
type propagateChartOfAccountsMessageRecord struct {
	Message string
	Name    string
}

// propagateChartOfAccountsMessageAudience passes records to acme.audiences.v1.AudienceService.
type propagateChartOfAccountsMessageAudience struct {
	client audiencesv1.AudienceServiceClient
}

func (s propagateChartOfAccountsMessageAudience) Push(ctx context.Context, rec propagateChartOfAccountsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneAudience, &audiencesv1.CloneAudienceRequest{RequestId: rec.Name, Audience: &audiencesv1.Audience{Description: rec.Message}})
	return err
}
