// Command marketplace-relay relays marketplace's records between the services that hold them.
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
	if err := mirrorGiftCardRulesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror gift card rules message failed", "error", err)
		failed++
	}
	if err := propagateDriverHomeID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate driver home id failed", "error", err)
		failed++
	}
	if err := pushShiftsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push shifts id failed", "error", err)
		failed++
	}
	if err := exportGetCollectionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export get collections id failed", "error", err)
		failed++
	}
	if err := backfillBuildingMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill building message failed", "error", err)
		failed++
	}
	if err := forwardInspectionWorkflowsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward inspection workflows status failed", "error", err)
		failed++
	}
	if err := relayPrescriptionMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay prescription message failed", "error", err)
		failed++
	}
	if err := replayVenueName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay venue name failed", "error", err)
		failed++
	}
	if err := propagateSeatMapsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate seat maps id failed", "error", err)
		failed++
	}
	if err := pushOrderNotesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push order notes message failed", "error", err)
		failed++
	}
	if err := carryPartnerIntegrationWorkflowStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry partner integration workflow status failed", "error", err)
		failed++
	}
	if err := mirrorSessionPreferencesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror session preferences status failed", "error", err)
		failed++
	}
	if err := handOffPendingStorageBinsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off pending storage bins message failed", "error", err)
		failed++
	}
	if err := handOffOrderReportMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off order report message failed", "error", err)
		failed++
	}
	if err := replayTranslationKeysStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay translation keys status failed", "error", err)
		failed++
	}
	if err := settleSponsorsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle sponsors message failed", "error", err)
		failed++
	}
	if err := pushEmployeeMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push employee message failed", "error", err)
		failed++
	}
	if err := exportPointsLedgerCalculationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export points ledger calculation id failed", "error", err)
		failed++
	}
	if err := forwardTierName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward tier name failed", "error", err)
		failed++
	}
	if err := carryFulfillmentMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry fulfillment message failed", "error", err)
		failed++
	}
	if err := mirrorForumsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror forums message failed", "error", err)
		failed++
	}
	if err := mirrorSoftwareLicenseRatesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror software license rates id failed", "error", err)
		failed++
	}
	if err := carryManifestsNumber(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry manifests number failed", "error", err)
		failed++
	}
	if err := forwardFulfillmentWorkflowMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward fulfillment workflow message failed", "error", err)
		failed++
	}
	if err := replayProductDecisionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay product decision status failed", "error", err)
		failed++
	}
	if err := relayPaymentInstrumentStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay payment instrument status failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
