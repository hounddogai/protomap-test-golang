// Command insights-mirror mirrors insights's records between the services that hold them.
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
	if err := propagateDisputeMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate dispute message failed", "error", err)
		failed++
	}
	if err := syncShipmentWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync shipment workflow id failed", "error", err)
		failed++
	}
	if err := syncManifestReportStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync manifest report status failed", "error", err)
		failed++
	}
	if err := handOffShiftTitle(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off shift title failed", "error", err)
		failed++
	}
	if err := pushGetVehiclesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push get vehicles id failed", "error", err)
		failed++
	}
	if err := forwardCartWorkflowsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward cart workflows token failed", "error", err)
		failed++
	}
	if err := carryPartnerWebhookKind(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry partner webhook kind failed", "error", err)
		failed++
	}
	if err := pushSearchIndexID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push search index id failed", "error", err)
		failed++
	}
	if err := propagateCustomerWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate customer workflow id failed", "error", err)
		failed++
	}
	if err := pushReviewModerationWorkflowSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push review moderation workflow subject failed", "error", err)
		failed++
	}
	if err := handOffCurrencyRateReportKind(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off currency rate report kind failed", "error", err)
		failed++
	}
	if err := pushConcessionStandID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push concession stand id failed", "error", err)
		failed++
	}
	if err := backfillFixedAssetMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill fixed asset message failed", "error", err)
		failed++
	}
	if err := exportProductStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export product status failed", "error", err)
		failed++
	}
	if err := exportPageCompositionNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export page composition notes failed", "error", err)
		failed++
	}
	if err := replayPerformersID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay performers id failed", "error", err)
		failed++
	}
	if err := carryOrderStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry order status failed", "error", err)
		failed++
	}
	if err := mirrorBuildingStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror building status failed", "error", err)
		failed++
	}
	if err := syncBoxOfficeSaleStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync box office sale status failed", "error", err)
		failed++
	}
	if err := settleArticlesToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle articles token failed", "error", err)
		failed++
	}
	if err := carrySubscriptionPlanWorkflowName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry subscription plan workflow name failed", "error", err)
		failed++
	}
	if err := syncSearchIndexVersionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync search index versions id failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
