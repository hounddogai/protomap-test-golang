// Command assortment-importer importers assortment's records between the services that hold them.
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
	if err := copyPromotionReportID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy promotion report id failed", "error", err)
		failed++
	}
	if err := routeChatRoomCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route chat room code failed", "error", err)
		failed++
	}
	if err := pushHouseholdWorkflowsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push household workflows status failed", "error", err)
		failed++
	}
	if err := relayPaymentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay payment id failed", "error", err)
		failed++
	}
	if err := relayCartRatesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay cart rates status failed", "error", err)
		failed++
	}
	if err := forwardPartnerIntegrationWorkflowStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward partner integration workflow status failed", "error", err)
		failed++
	}
	if err := propagateCarrierRateDecisionDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate carrier rate decision description failed", "error", err)
		failed++
	}
	if err := mirrorSavedListID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror saved list id failed", "error", err)
		failed++
	}
	if err := carryCashPositionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry cash position status failed", "error", err)
		failed++
	}
	if err := routeFanSessionSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route fan session subject failed", "error", err)
		failed++
	}
	if err := mirrorDemandForecastStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror demand forecast status failed", "error", err)
		failed++
	}
	if err := relaySoftwareLicenseID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay software license id failed", "error", err)
		failed++
	}
	if err := exportRoleName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export role name failed", "error", err)
		failed++
	}
	if err := settleUsageRecordCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle usage record code failed", "error", err)
		failed++
	}
	if err := replayProductReviewMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay product review message failed", "error", err)
		failed++
	}
	if err := relayPaymentInstrumentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay payment instrument id failed", "error", err)
		failed++
	}
	if err := replayPartnerOrdersStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay partner orders status failed", "error", err)
		failed++
	}
	if err := carryGiftCardTransactionWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry gift card transaction workflow id failed", "error", err)
		failed++
	}
	if err := settleAppointmentsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle appointments message failed", "error", err)
		failed++
	}
	if err := pushCurrencyRatesCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push currency rates code failed", "error", err)
		failed++
	}
	if err := forwardDocumentMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward document message failed", "error", err)
		failed++
	}
	if err := syncSessionEligibilityStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync session eligibility status failed", "error", err)
		failed++
	}
	if err := pushSavedListsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push saved lists id failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
