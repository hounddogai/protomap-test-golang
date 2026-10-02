package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateSearchIndexStatus reads acme.search.v1.SearchIndexService/DeleteSearchIndex and hands what it keeps to the sink of its kind.
func propagateSearchIndexStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := searchv1.NewSearchIndexServiceClient(conn)
	resp, err := reader.DeleteSearchIndex(ctx, &searchv1.DeleteSearchIndexRequest{Reason: "current-propagate-search-index-status"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchIndexService/DeleteSearchIndex: %w", err)
	}
	rec := propagateSearchIndexStatusRecord{
		Status:        text.Normalize(resp.GetResult().GetStatus()),
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
	}
	return actOnPropagateSearchIndexStatus(ctx, "loyalty-member-approval", rec, conn)
}

// propagateSearchIndexStatusTarget is where propagateSearchIndexStatus hands each record.
type propagateSearchIndexStatusTarget interface {
	Send(ctx context.Context, rec propagateSearchIndexStatusRecord) error
}

// propagateSearchIndexStatusRecord is what propagateSearchIndexStatus keeps of each DeleteSearchIndex response.
type propagateSearchIndexStatusRecord struct {
	Status        string
	Message       string
	CorrelationID string
}

// propagateSearchIndexStatusLoyaltyMemberApproval passes records to acme.loyalty.v1.LoyaltyMemberApprovalService.
type propagateSearchIndexStatusLoyaltyMemberApproval struct {
	client loyaltyv1.LoyaltyMemberApprovalServiceClient
}

func (s propagateSearchIndexStatusLoyaltyMemberApproval) Send(ctx context.Context, rec propagateSearchIndexStatusRecord) error {
	_, err := s.client.DelegateLoyaltyMemberApproval(ctx, &loyaltyv1.DelegateLoyaltyMemberApprovalRequest{LoyaltyMemberId: rec.Message, Details: &loyaltyv1.DelegateLoyaltyMemberApprovalRequest_Details{Comment: rec.Status}, Reason: rec.CorrelationID})
	return err
}

// propagateSearchIndexStatusLedgerAccountValidation hands records to acme.ledger.v1.LedgerAccountValidationService.
type propagateSearchIndexStatusLedgerAccountValidation struct {
	client ledgerv1.LedgerAccountValidationServiceClient
}

func (s propagateSearchIndexStatusLedgerAccountValidation) Send(ctx context.Context, rec propagateSearchIndexStatusRecord) error {
	_, err := s.client.LintLedgerAccounts(ctx, &ledgerv1.LintLedgerAccountsRequest{LedgerAccount: &ledgerv1.LedgerAccount{CurrencyCode: rec.Status, LedgerAccountId: rec.Message}})
	return err
}

// propagateSearchIndexStatusRiskAssessmentApproval sends records to acme.fraud.v1.RiskAssessmentApprovalService.
type propagateSearchIndexStatusRiskAssessmentApproval struct {
	client fraudv1.RiskAssessmentApprovalServiceClient
}

func (s propagateSearchIndexStatusRiskAssessmentApproval) Send(ctx context.Context, rec propagateSearchIndexStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentRiskAssessmentApproval, &fraudv1.CommentRiskAssessmentApprovalRequest{Details: &fraudv1.CommentRiskAssessmentApprovalRequest_Details{Comment: rec.Message}})
	return err
}

// actOnPropagateSearchIndexStatus runs the action registered for kind.
func actOnPropagateSearchIndexStatus(ctx context.Context, kind string, rec propagateSearchIndexStatusRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"loyalty-member-approval": func(ctx context.Context) error {
			return propagateSearchIndexStatusLoyaltyMemberApproval{client: loyaltyv1.NewLoyaltyMemberApprovalServiceClient(conn)}.Send(ctx, rec)
		},
		"ledger-account-validation": func(ctx context.Context) error {
			return propagateSearchIndexStatusLedgerAccountValidation{client: ledgerv1.NewLedgerAccountValidationServiceClient(conn)}.Send(ctx, rec)
		},
		"risk-assessment-approval": func(ctx context.Context) error {
			return propagateSearchIndexStatusRiskAssessmentApproval{client: fraudv1.NewRiskAssessmentApprovalServiceClient(conn)}.Send(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
