// Command vendorhub-reconciler reconcilers vendorhub's records between the services that hold them.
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
	if err := copyPaymentInstrumentStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy payment instrument status failed", "error", err)
		failed++
	}
	if err := carryFuelCardStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry fuel card status failed", "error", err)
		failed++
	}
	if err := forwardReplenishmentPlansID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward replenishment plans id failed", "error", err)
		failed++
	}
	if err := carryGetAnomaliesToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry get anomalies token failed", "error", err)
		failed++
	}
	if err := handOffPriceOverrideWorkflowDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off price override workflow description failed", "error", err)
		failed++
	}
	if err := forwardCurrencyRateID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward currency rate id failed", "error", err)
		failed++
	}
	if err := routeCollectionCaseSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route collection case subject failed", "error", err)
		failed++
	}
	if err := copyBackorderCalculationMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy backorder calculation message failed", "error", err)
		failed++
	}
	if err := backfillSearchQueriesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill search queries message failed", "error", err)
		failed++
	}
	if err := relayStockReservationApprovalStatusID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay stock reservation approval status id failed", "error", err)
		failed++
	}
	if err := handOffPickListMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off pick list message failed", "error", err)
		failed++
	}
	if err := relayWatchlistExpiryID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay watchlist expiry id failed", "error", err)
		failed++
	}
	if err := mirrorRateLimitMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror rate limit message failed", "error", err)
		failed++
	}
	if err := copyPromotionApprovalMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy promotion approval message failed", "error", err)
		failed++
	}
	if err := exportSavedListMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export saved list message failed", "error", err)
		failed++
	}
	if err := relayChartOfAccountsName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay chart of accounts name failed", "error", err)
		failed++
	}
	if err := mirrorCampaignExpiryID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror campaign expiry id failed", "error", err)
		failed++
	}
	if err := backfillPromotionDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill promotion description failed", "error", err)
		failed++
	}
	if err := settleLineageNodesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle lineage nodes status failed", "error", err)
		failed++
	}
	if err := carryPaymentNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry payment notes failed", "error", err)
		failed++
	}
	if err := syncCampaignWorkflowMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync campaign workflow message failed", "error", err)
		failed++
	}
	if err := replayPerformersUri(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay performers uri failed", "error", err)
		failed++
	}
	if err := exportRefundNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export refund notes failed", "error", err)
		failed++
	}
	if err := carryCampaignID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry campaign id failed", "error", err)
		failed++
	}
	if err := mirrorVideoVisitCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror video visit code failed", "error", err)
		failed++
	}
	if err := propagateSearchQueryID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate search query id failed", "error", err)
		failed++
	}
	if err := syncVenueEligibilityStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync venue eligibility status failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
