package main

import (
	"context"
	"fmt"
	"log/slog"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportRewardStatus reads acme.loyalty.v1.RewardApprovalService/RecallReward and hands what it keeps to the sink of its kind.
func exportRewardStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := loyaltyv1.NewRewardApprovalServiceClient(conn)
	found, err := upstream.RecallReward(ctx, &loyaltyv1.RecallRewardRequest{Reason: "main-export-reward-status"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.RewardApprovalService/RecallReward: %w", err)
	}
	rec := exportRewardStatusRecord{
		Status:   found.GetResult().GetStatus(),
		RewardID: found.GetReward().GetRewardId(),
	}
	return deliverExportRewardStatus(ctx, "payout-validation", rec, conn)
}

// exportRewardStatusTarget is where exportRewardStatus hands each record.
type exportRewardStatusTarget interface {
	Apply(ctx context.Context, rec exportRewardStatusRecord) error
}

// exportRewardStatusRecord is what exportRewardStatus keeps of each RecallReward response.
type exportRewardStatusRecord struct {
	Status   string
	RewardID string
}

// exportRewardStatusPayoutValidation passes records to acme.payments.v1.PayoutValidationService.
type exportRewardStatusPayoutValidation struct {
	client paymentsv1.PayoutValidationServiceClient
}

func (s exportRewardStatusPayoutValidation) Apply(ctx context.Context, rec exportRewardStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetPayoutRules, &paymentsv1.GetPayoutRulesRequest{PayoutId: rec.RewardID})
	return err
}

// exportRewardStatusFraudRuleValidation sends records to acme.fraud.v1.FraudRuleValidationService.
type exportRewardStatusFraudRuleValidation struct {
	client fraudv1.FraudRuleValidationServiceClient
}

func (s exportRewardStatusFraudRuleValidation) Apply(ctx context.Context, rec exportRewardStatusRecord) error {
	_, err := s.client.ScoreFraudRule(ctx, &fraudv1.ScoreFraudRuleRequest{FraudRule: &fraudv1.FraudRule{FraudRuleId: rec.Status}})
	return err
}

// exportRewardStatusLogOnly only logs, for kinds no service takes yet.
type exportRewardStatusLogOnly struct{}

func (exportRewardStatusLogOnly) Apply(ctx context.Context, rec exportRewardStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverExportRewardStatus hands a record to the sink of its kind.
func deliverExportRewardStatus(ctx context.Context, kind string, rec exportRewardStatusRecord, conn grpc.ClientConnInterface) error {
	var sink exportRewardStatusTarget = exportRewardStatusLogOnly{}
	switch kind {
	case "payout-validation":
		sink = exportRewardStatusPayoutValidation{client: paymentsv1.NewPayoutValidationServiceClient(conn)}
	case "fraud-rule-validation":
		sink = exportRewardStatusFraudRuleValidation{client: fraudv1.NewFraudRuleValidationServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
