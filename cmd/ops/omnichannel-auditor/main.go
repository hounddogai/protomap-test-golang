// Command omnichannel-auditor auditors omnichannel's records between the services that hold them.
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	conn, err := grpc.NewClient(*mesh, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(grpcx.Bearer{Token: os.Getenv("ACME_TOKEN"), Tenant: *tenant}))
	if err != nil {
		slog.Error("dial", "error", err)
		os.Exit(1)
	}
	defer conn.Close()
	failed := 0
	if err := routeProductMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route product message failed", "error", err)
		failed++
	}
	if err := exportDeliveryNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export delivery notes failed", "error", err)
		failed++
	}
	if err := backfillCategoryApprovalStatusStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill category approval status status failed", "error", err)
		failed++
	}
	if err := replayRoleID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay role id failed", "error", err)
		failed++
	}
	if err := copyGiftCardTransactionApprovalID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy gift card transaction approval id failed", "error", err)
		failed++
	}
	if err := replayPartnerWebhookMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay partner webhook message failed", "error", err)
		failed++
	}
	if err := settleFeatureFlagRulesDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle feature flag rules description failed", "error", err)
		failed++
	}
	if err := exportLabelingTaskMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export labeling task message failed", "error", err)
		failed++
	}
	if err := mirrorSessionsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror sessions message failed", "error", err)
		failed++
	}
	if err := propagateSellerPayoutScheduleTotalsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate seller payout schedule totals id failed", "error", err)
		failed++
	}
	if err := relayRiskAssessmentWorkflowStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay risk assessment workflow status failed", "error", err)
		failed++
	}
	if err := settleGiftCardTransactionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle gift card transactions id failed", "error", err)
		failed++
	}
	if err := propagatePendingShippingQuotesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate pending shipping quotes status failed", "error", err)
		failed++
	}
	if err := handOffPartnerWebhookMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off partner webhook message failed", "error", err)
		failed++
	}
	if err := pushCollectionCasesTimezone(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push collection cases timezone failed", "error", err)
		failed++
	}
	if err := handOffAPICredentialVersionsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off api credential versions status failed", "error", err)
		failed++
	}
	if err := handOffShiftTitle(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off shift title failed", "error", err)
		failed++
	}
	if err := relayBillingAccountsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay billing accounts id failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
