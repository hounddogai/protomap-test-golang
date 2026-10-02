package main

import (
	"context"
	"fmt"

	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// propagatePayoutsStatus reads acme.payments.v1.PayoutSyncService/PullPayouts and hands what it keeps to the sink of its kind.
func propagatePayoutsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := paymentsv1.NewPayoutSyncServiceClient(conn)
	got, err := origin.PullPayouts(ctx, &paymentsv1.PullPayoutsRequest{Reason: "nightly-propagate-payouts-status"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PayoutSyncService/PullPayouts: %w", err)
	}
	row := propagatePayoutsStatusRecord{
		Status:      text.Normalize(got.GetOutcome().GetStatus()),
		ReferenceID: got.GetOutcome().GetReferenceId(),
	}
	sinks := []propagatePayoutsStatusDestination{
		propagatePayoutsStatusLedgerAccountQuery{client: ledgerv1.NewLedgerAccountQueryServiceClient(conn)},
		propagatePayoutsStatusTierLifecycle{client: loyaltyv1.NewTierLifecycleServiceClient(conn)},
	}
	return sinks[1].Write(ctx, row)
}

// propagatePayoutsStatusDestination is where propagatePayoutsStatus hands each record.
type propagatePayoutsStatusDestination interface {
	Write(ctx context.Context, rec propagatePayoutsStatusRecord) error
}

// propagatePayoutsStatusRecord is what propagatePayoutsStatus keeps of each PullPayouts response.
type propagatePayoutsStatusRecord struct {
	Status      string
	ReferenceID string
}

// propagatePayoutsStatusLedgerAccountQuery passes records to acme.ledger.v1.LedgerAccountQueryService.
type propagatePayoutsStatusLedgerAccountQuery struct {
	client ledgerv1.LedgerAccountQueryServiceClient
}

func (s propagatePayoutsStatusLedgerAccountQuery) Write(ctx context.Context, rec propagatePayoutsStatusRecord) error {
	_, err := s.client.PeekLedgerAccount(ctx, &ledgerv1.PeekLedgerAccountRequest{LedgerAccountId: rec.Status})
	return err
}

// propagatePayoutsStatusTierLifecycle writes records to acme.loyalty.v1.TierLifecycleService.
type propagatePayoutsStatusTierLifecycle struct {
	client loyaltyv1.TierLifecycleServiceClient
}

func (s propagatePayoutsStatusTierLifecycle) Write(ctx context.Context, rec propagatePayoutsStatusRecord) error {
	_, err := s.client.RenewTier(ctx, &loyaltyv1.RenewTierRequest{Details: &loyaltyv1.RenewTierRequest_Details{ReasonCode: rec.Status}, Reason: rec.ReferenceID})
	return err
}
