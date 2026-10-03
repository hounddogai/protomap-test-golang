// Command pricingops-replicator replicators pricingops's records between the services that hold them.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	mesh := flag.String("mesh", "localhost:15001", "the sidecar that reaches every service")
	tenant := flag.String("tenant", "", "the tenant to work for")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Hour)
	defer cancel()
	conn, err := grpc.NewClient(*mesh, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(grpcx.Bearer{Token: os.Getenv("ACME_TOKEN"), Tenant: *tenant}))
	if err != nil {
		slog.Error("dial", "error", err)
		os.Exit(1)
	}
	defer conn.Close()
	failed := 0
	if err := relayUsageRecordApprovalStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay usage record approval status failed", "error", err)
		failed++
	}
	if err := exportLandingPageWorkflowNumber(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export landing page workflow number failed", "error", err)
		failed++
	}
	if err := propagateReplenishmentPlanRatesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate replenishment plan rates id failed", "error", err)
		failed++
	}
	if err := relayProductCalculationMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay product calculation message failed", "error", err)
		failed++
	}
	if err := relaySponsorMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay sponsor message failed", "error", err)
		failed++
	}
	if err := handOffCouponMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off coupon message failed", "error", err)
		failed++
	}
	if err := relayDemandForecastsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay demand forecasts token failed", "error", err)
		failed++
	}
	if err := carryRedemptionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry redemption id failed", "error", err)
		failed++
	}
	if err := exportHouseholdReportID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export household report id failed", "error", err)
		failed++
	}
	if err := mirrorFraudRuleWorkflowStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror fraud rule workflow status failed", "error", err)
		failed++
	}
	if err := replayFeatureFlagMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay feature flag message failed", "error", err)
		failed++
	}
	if err := propagateDeliveryID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate delivery id failed", "error", err)
		failed++
	}
	if err := routeDemandForecastsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route demand forecasts token failed", "error", err)
		failed++
	}
	if err := exportRewardStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export reward status failed", "error", err)
		failed++
	}
	if err := handOffOrderNoteDecisionMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off order note decision message failed", "error", err)
		failed++
	}
	if err := backfillCartStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill cart status failed", "error", err)
		failed++
	}
	if err := routeCartCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route cart code failed", "error", err)
		failed++
	}
	if err := forwardSearchIndexVersionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward search index version id failed", "error", err)
		failed++
	}
	if err := carrySubscriptionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry subscription status failed", "error", err)
		failed++
	}
	if err := copyReviewVoteSource(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy review vote source failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
