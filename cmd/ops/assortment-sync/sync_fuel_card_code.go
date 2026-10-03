package main

import (
	"context"
	"fmt"

	bankingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/banking/v1"
	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// syncFuelCardCode reads acme.fuel.v1.FuelCardCalculationService/CalculateFuelCard and hands what it keeps to the sink of its kind.
func syncFuelCardCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := fuelv1.NewFuelCardCalculationServiceClient(conn)
	got, err := reader.CalculateFuelCard(ctx, &fuelv1.CalculateFuelCardRequest{FuelCardId: "live-sync-fuel-card-code"})
	if err != nil {
		return fmt.Errorf("acme.fuel.v1.FuelCardCalculationService/CalculateFuelCard: %w", err)
	}
	record := syncFuelCardCodeRecord{
		CurrencyCode:          text.Normalize(got.GetFuelCard().GetCurrencyCode()),
		BreakdownCurrencyCode: got.GetBreakdown().GetCurrencyCode(),
		FuelCardID:            got.GetFuelCard().GetFuelCardId(),
		Status:                got.GetResult().GetStatus(),
	}
	for _, sink := range []syncFuelCardCodeSink{
		syncFuelCardCodeTierReporting{client: loyaltyv1.NewTierReportingServiceClient(conn)},
		syncFuelCardCodeBankAccount{client: bankingv1.NewBankAccountServiceClient(conn)},
	} {
		if err := sink.Push(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// syncFuelCardCodeSink is where syncFuelCardCode hands each record.
type syncFuelCardCodeSink interface {
	Push(ctx context.Context, rec syncFuelCardCodeRecord) error
}

// syncFuelCardCodeRecord is what syncFuelCardCode keeps of each CalculateFuelCard response.
type syncFuelCardCodeRecord struct {
	CurrencyCode          string
	BreakdownCurrencyCode string
	FuelCardID            string
	Status                string
}

// syncFuelCardCodeTierReporting hands records to acme.loyalty.v1.TierReportingService.
type syncFuelCardCodeTierReporting struct {
	client loyaltyv1.TierReportingServiceClient
}

func (s syncFuelCardCodeTierReporting) Push(ctx context.Context, rec syncFuelCardCodeRecord) error {
	_, err := s.client.DeleteTierReport(ctx, &loyaltyv1.DeleteTierReportRequest{Etag: rec.Status, Reason: rec.FuelCardID, TierId: rec.CurrencyCode})
	return err
}

// syncFuelCardCodeBankAccount sends records to acme.banking.v1.BankAccountService.
type syncFuelCardCodeBankAccount struct {
	client bankingv1.BankAccountServiceClient
}

func (s syncFuelCardCodeBankAccount) Push(ctx context.Context, rec syncFuelCardCodeRecord) error {
	_, err := s.client.GetBankAccount(ctx, &bankingv1.GetBankAccountRequest{BankAccountId: rec.FuelCardID})
	return err
}
