// Command vendorhub-backfill backfills vendorhub's records between the services that hold them.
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
	if err := carryProductVariantID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry product variant id failed", "error", err)
		failed++
	}
	if err := syncLoanApplicationsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync loan applications id failed", "error", err)
		failed++
	}
	if err := backfillSellerPayoutScheduleTitle(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill seller payout schedule title failed", "error", err)
		failed++
	}
	if err := syncCustomerID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync customer id failed", "error", err)
		failed++
	}
	if err := backfillSessionTestNoticeID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill session test notice id failed", "error", err)
		failed++
	}
	if err := syncManifestReportMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync manifest report message failed", "error", err)
		failed++
	}
	if err := exportUsersMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export users message failed", "error", err)
		failed++
	}
	if err := settleSubscriptionPlansStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle subscription plans status failed", "error", err)
		failed++
	}
	if err := handOffDriverHomeID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off driver home id failed", "error", err)
		failed++
	}
	if err := syncSoftwareLicenseID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync software license id failed", "error", err)
		failed++
	}
	if err := relaySubscriptionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay subscription id failed", "error", err)
		failed++
	}
	if err := replayPendingConsentRecordsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay pending consent records token failed", "error", err)
		failed++
	}
	if err := routeWorkspacesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route workspaces status failed", "error", err)
		failed++
	}
	if err := forwardPortalHomesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward portal homes id failed", "error", err)
		failed++
	}
	if err := handOffConversationCalculationMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off conversation calculation message failed", "error", err)
		failed++
	}
	if err := syncWorkspaceID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync workspace id failed", "error", err)
		failed++
	}
	if err := replayAccessPoliciesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay access policies status failed", "error", err)
		failed++
	}
	if err := handOffHouseholdDecisionName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off household decision name failed", "error", err)
		failed++
	}
	if err := relayPackingSlipStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay packing slip status failed", "error", err)
		failed++
	}
	if err := carryBrandStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry brand status failed", "error", err)
		failed++
	}
	if err := replaySellerListingID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay seller listing id failed", "error", err)
		failed++
	}
	if err := settlePromotionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle promotion status failed", "error", err)
		failed++
	}
	if err := replayAppointmentsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay appointments token failed", "error", err)
		failed++
	}
	if err := carryCategoriesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry categories message failed", "error", err)
		failed++
	}
	if err := carryReturnLabelWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry return label workflow id failed", "error", err)
		failed++
	}
	if err := mirrorFraudSignalID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror fraud signal id failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
