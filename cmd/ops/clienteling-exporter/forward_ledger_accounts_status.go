package main

import (
	"context"
	"fmt"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardLedgerAccountsStatus reads acme.ledger.v1.LedgerAccountQueryService/FindLedgerAccounts and hands what it keeps to the sink of its kind.
func forwardLedgerAccountsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ledgerv1.NewLedgerAccountQueryServiceClient(conn)
	found, err := source.FindLedgerAccounts(ctx, &ledgerv1.FindLedgerAccountsRequest{OrderBy: "primary-forward-ledger-accounts-status"})
	if err != nil {
		return fmt.Errorf("acme.ledger.v1.LedgerAccountQueryService/FindLedgerAccounts: %w", err)
	}
	entry := forwardLedgerAccountsStatusRecord{
		Status:        found.GetResult().GetStatus(),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	return actOnForwardLedgerAccountsStatus(ctx, "access-policy", entry, conn)
}

// forwardLedgerAccountsStatusWriter is where forwardLedgerAccountsStatus hands each record.
type forwardLedgerAccountsStatusWriter interface {
	Push(ctx context.Context, rec forwardLedgerAccountsStatusRecord) error
}

// forwardLedgerAccountsStatusRecord is what forwardLedgerAccountsStatus keeps of each FindLedgerAccounts response.
type forwardLedgerAccountsStatusRecord struct {
	Status        string
	CorrelationID string
}

// forwardLedgerAccountsStatusAccessPolicy writes records to acme.authorization.v1.AccessPolicyService.
type forwardLedgerAccountsStatusAccessPolicy struct {
	client authorizationv1.AccessPolicyServiceClient
}

func (s forwardLedgerAccountsStatusAccessPolicy) Push(ctx context.Context, rec forwardLedgerAccountsStatusRecord) error {
	_, err := s.client.GetAccessPolicy(ctx, &authorizationv1.GetAccessPolicyRequest{AccessPolicyId: rec.CorrelationID})
	return err
}

// forwardLedgerAccountsStatusPolicyCalculation sends records to acme.insurance.v1.PolicyCalculationService.
type forwardLedgerAccountsStatusPolicyCalculation struct {
	client insurancev1.PolicyCalculationServiceClient
}

func (s forwardLedgerAccountsStatusPolicyCalculation) Push(ctx context.Context, rec forwardLedgerAccountsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculatePolicies, &insurancev1.RecalculatePoliciesRequest{Reason: rec.Status})
	return err
}

// actOnForwardLedgerAccountsStatus runs the action registered for kind.
func actOnForwardLedgerAccountsStatus(ctx context.Context, kind string, rec forwardLedgerAccountsStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"access-policy": func(ctx context.Context) error {
			return forwardLedgerAccountsStatusAccessPolicy{client: authorizationv1.NewAccessPolicyServiceClient(conn)}.Push(ctx, rec)
		},
		"policy-calculation": func(ctx context.Context) error {
			return forwardLedgerAccountsStatusPolicyCalculation{client: insurancev1.NewPolicyCalculationServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
