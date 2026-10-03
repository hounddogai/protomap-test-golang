// Command replenishment-reconciler reconcilers replenishment's records between the services that hold them.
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
	if err := exportParcelName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export parcel name failed", "error", err)
		failed++
	}
	if err := backfillMerchandisingRuleApprovalID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill merchandising rule approval id failed", "error", err)
		failed++
	}
	if err := syncCampaignTitle(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync campaign title failed", "error", err)
		failed++
	}
	if err := handOffSavedListCalculationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off saved list calculation id failed", "error", err)
		failed++
	}
	if err := relaySellerEligibilityMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay seller eligibility message failed", "error", err)
		failed++
	}
	if err := replayManagedDeviceStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay managed device status failed", "error", err)
		failed++
	}
	if err := carryExperimentMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry experiment message failed", "error", err)
		failed++
	}
	if err := settlePaymentInstrumentReportStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle payment instrument report status failed", "error", err)
		failed++
	}
	if err := copyAccessPoliciesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy access policies id failed", "error", err)
		failed++
	}
	if err := exportAuditEventID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export audit event id failed", "error", err)
		failed++
	}
	if err := mirrorSecretsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror secrets id failed", "error", err)
		failed++
	}
	if err := exportMediaAssetsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export media assets id failed", "error", err)
		failed++
	}
	if err := pushWatchlistStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push watchlist status failed", "error", err)
		failed++
	}
	if err := settlePatientMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle patient message failed", "error", err)
		failed++
	}
	if err := propagateSearchIndexStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate search index status failed", "error", err)
		failed++
	}
	if err := copyGiftCardBatchMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy gift card batch message failed", "error", err)
		failed++
	}
	if err := replayTierLifecycleMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay tier lifecycle message failed", "error", err)
		failed++
	}
	if err := carryLandingPageWorkflowNumber(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry landing page workflow number failed", "error", err)
		failed++
	}
	if err := carryPerformerID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry performer id failed", "error", err)
		failed++
	}
	if err := backfillProductReviewApprovalStatusID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill product review approval status id failed", "error", err)
		failed++
	}
	if err := settleDriverID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle driver id failed", "error", err)
		failed++
	}
	if err := exportLabelingTaskMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export labeling task message failed", "error", err)
		failed++
	}
	if err := forwardShippingQuotesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward shipping quotes id failed", "error", err)
		failed++
	}
	if err := forwardHouseholdsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward households id failed", "error", err)
		failed++
	}
	if err := pushRestockDecisionLifecycleName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push restock decision lifecycle name failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
