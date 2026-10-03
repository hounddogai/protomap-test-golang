// Command clienteling-exporter exporters clienteling's records between the services that hold them.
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
	if err := syncCorporateEventsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync corporate events id failed", "error", err)
		failed++
	}
	if err := syncShipmentCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync shipment code failed", "error", err)
		failed++
	}
	if err := handOffRenewalScheduleTitle(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off renewal schedule title failed", "error", err)
		failed++
	}
	if err := mirrorSeatMapsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror seat maps token failed", "error", err)
		failed++
	}
	if err := pushProductWorkflowCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push product workflow code failed", "error", err)
		failed++
	}
	if err := copyRewardDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy reward description failed", "error", err)
		failed++
	}
	if err := settleBillingAccountsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle billing accounts id failed", "error", err)
		failed++
	}
	if err := forwardLedgerAccountsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward ledger accounts status failed", "error", err)
		failed++
	}
	if err := pushGetTimesheetsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push get timesheets id failed", "error", err)
		failed++
	}
	if err := handOffReturnLabelID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off return label id failed", "error", err)
		failed++
	}
	if err := propagateMetricSeriesCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate metric series code failed", "error", err)
		failed++
	}
	if err := syncSearchQueryKind(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync search query kind failed", "error", err)
		failed++
	}
	if err := mirrorStockMovementID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror stock movement id failed", "error", err)
		failed++
	}
	if err := syncStorefrontSessionSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync storefront session subject failed", "error", err)
		failed++
	}
	if err := exportGiftCardTransactionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export gift card transactions id failed", "error", err)
		failed++
	}
	if err := exportParcelRulesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export parcel rules id failed", "error", err)
		failed++
	}
	if err := routeFulfillmentExceptionWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route fulfillment exception workflow id failed", "error", err)
		failed++
	}
	if err := relayDisputeID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay dispute id failed", "error", err)
		failed++
	}
	if err := syncPriceListsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync price lists id failed", "error", err)
		failed++
	}
	if err := copyRestockDecisionDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy restock decision description failed", "error", err)
		failed++
	}
	if err := carryAuditEventsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry audit events message failed", "error", err)
		failed++
	}
	if err := exportManifestNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export manifest notes failed", "error", err)
		failed++
	}
	if err := syncShippingQuotesToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync shipping quotes token failed", "error", err)
		failed++
	}
	if err := propagateCarePlanID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate care plan id failed", "error", err)
		failed++
	}
	if err := pushDatasetID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push dataset id failed", "error", err)
		failed++
	}
	if err := replaySynonymVersionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay synonym version id failed", "error", err)
		failed++
	}
	if err := forwardSellerScorecardMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward seller scorecard message failed", "error", err)
		failed++
	}
	if err := backfillReviewVoteMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill review vote message failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
