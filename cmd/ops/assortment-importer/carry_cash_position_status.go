package main

import (
	"context"
	"fmt"
	"os"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	bankingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/banking/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	treasuryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/treasury/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryCashPositionStatus reads acme.treasury.v1.CashPositionService/UpdateCashPosition and hands what it keeps to the sink of its kind.
func carryCashPositionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := treasuryv1.NewCashPositionServiceClient(conn)
	reply, err := reader.UpdateCashPosition(ctx, &treasuryv1.UpdateCashPositionRequest{})
	if err != nil {
		return fmt.Errorf("acme.treasury.v1.CashPositionService/UpdateCashPosition: %w", err)
	}
	rec := carryCashPositionStatusRecord{
		Status:       reply.GetResult().GetStatus(),
		CurrencyCode: reply.GetCashPosition().GetCurrencyCode(),
	}
	sinks := map[string]carryCashPositionStatusSink{
		"consent-record-workflow": carryCashPositionStatusConsentRecordWorkflow{client: customersv1.NewConsentRecordWorkflowServiceClient(conn)},
		"bank-account":            carryCashPositionStatusBankAccount{client: bankingv1.NewBankAccountServiceClient(conn)},
		"fixed-asset-query":       carryCashPositionStatusFixedAssetQuery{client: assetsv1.NewFixedAssetQueryServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("CARRY_CASH_POSITION_STATUS_TARGET")]
	if !ok {
		return nil
	}
	return sink.Forward(ctx, rec)
}

// carryCashPositionStatusSink is where carryCashPositionStatus hands each record.
type carryCashPositionStatusSink interface {
	Forward(ctx context.Context, rec carryCashPositionStatusRecord) error
}

// carryCashPositionStatusRecord is what carryCashPositionStatus keeps of each UpdateCashPosition response.
type carryCashPositionStatusRecord struct {
	Status       string
	CurrencyCode string
}

// carryCashPositionStatusConsentRecordWorkflow passes records to acme.customers.v1.ConsentRecordWorkflowService.
type carryCashPositionStatusConsentRecordWorkflow struct {
	client customersv1.ConsentRecordWorkflowServiceClient
}

func (s carryCashPositionStatusConsentRecordWorkflow) Forward(ctx context.Context, rec carryCashPositionStatusRecord) error {
	_, err := s.client.PauseConsentRecordWorkflow(ctx, &customersv1.PauseConsentRecordWorkflowRequest{ConsentRecord: &customersv1.ConsentRecord{CorrelationId: rec.Status}, Reason: rec.CurrencyCode})
	return err
}

// carryCashPositionStatusBankAccount writes records to acme.banking.v1.BankAccountService.
type carryCashPositionStatusBankAccount struct {
	client bankingv1.BankAccountServiceClient
}

func (s carryCashPositionStatusBankAccount) Forward(ctx context.Context, rec carryCashPositionStatusRecord) error {
	_, err := s.client.ListBankAccounts(ctx, &bankingv1.ListBankAccountsRequest{Page: &commonv1.PageRequest{PageToken: rec.CurrencyCode}})
	return err
}

// carryCashPositionStatusFixedAssetQuery hands records to acme.assets.v1.FixedAssetQueryService.
type carryCashPositionStatusFixedAssetQuery struct {
	client assetsv1.FixedAssetQueryServiceClient
}

func (s carryCashPositionStatusFixedAssetQuery) Forward(ctx context.Context, rec carryCashPositionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseFixedAssets, &assetsv1.BrowseFixedAssetsRequest{Filter: &assetsv1.BrowseFixedAssetsRequest_Filter{Query: rec.CurrencyCode}, Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}
