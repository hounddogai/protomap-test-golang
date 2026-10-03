// Command marketplace-sweeper sweepers marketplace's records between the services that hold them.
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
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()
	conn, err := grpc.NewClient(*mesh, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(grpcx.Bearer{Token: os.Getenv("ACME_TOKEN"), Tenant: *tenant}))
	if err != nil {
		slog.Error("dial", "error", err)
		os.Exit(1)
	}
	defer conn.Close()
	failed := 0
	if err := carryPriceOverrideWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry price override workflow id failed", "error", err)
		failed++
	}
	if err := pushPriceQuoteApprovalStatusStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push price quote approval status status failed", "error", err)
		failed++
	}
	if err := backfillCartRuleID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill cart rule id failed", "error", err)
		failed++
	}
	if err := routePutawayTaskMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route putaway task message failed", "error", err)
		failed++
	}
	if err := handOffCartsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off carts status failed", "error", err)
		failed++
	}
	if err := routeWorkspaceStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route workspace status failed", "error", err)
		failed++
	}
	if err := syncDocumentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync document id failed", "error", err)
		failed++
	}
	if err := propagatePayoutsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate payouts status failed", "error", err)
		failed++
	}
	if err := relaySubscriptionPlanMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay subscription plan message failed", "error", err)
		failed++
	}
	if err := mirrorOrderNoteID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror order note id failed", "error", err)
		failed++
	}
	if err := handOffSellerPayoutScheduleID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off seller payout schedule id failed", "error", err)
		failed++
	}
	if err := replayUsageRecordKind(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay usage record kind failed", "error", err)
		failed++
	}
	if err := propagateRedemptionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate redemptions id failed", "error", err)
		failed++
	}
	if err := backfillReviewsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill reviews status failed", "error", err)
		failed++
	}
	if err := relayWorkOrderRatesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay work order rates message failed", "error", err)
		failed++
	}
	if err := backfillPartnerIntegrationWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill partner integration workflow id failed", "error", err)
		failed++
	}
	if err := exportDeliveriesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export deliveries status failed", "error", err)
		failed++
	}
	if err := carrySuppliersID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry suppliers id failed", "error", err)
		failed++
	}
	if err := mirrorOrderNoteStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror order note status failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
