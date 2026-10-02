// Command assortment-sync syncs assortment's records between the services that hold them.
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
	if err := exportEmployeesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export employees message failed", "error", err)
		failed++
	}
	if err := settleYardID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle yard id failed", "error", err)
		failed++
	}
	if err := forwardWorkspaceSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward workspace subject failed", "error", err)
		failed++
	}
	if err := replayCategoryRatesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay category rates message failed", "error", err)
		failed++
	}
	if err := syncFuelCardCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync fuel card code failed", "error", err)
		failed++
	}
	if err := pushSecretStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push secret status failed", "error", err)
		failed++
	}
	if err := replayCollectionCaseStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay collection case status failed", "error", err)
		failed++
	}
	if err := handOffRedemptionImportStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off redemption import status failed", "error", err)
		failed++
	}
	if err := pushTripsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push trips status failed", "error", err)
		failed++
	}
	if err := replayRewardCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay reward code failed", "error", err)
		failed++
	}
	if err := forwardYardID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward yard id failed", "error", err)
		failed++
	}
	if err := exportSessionVersionsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export session versions status failed", "error", err)
		failed++
	}
	if err := backfillMerchandisingRuleApprovalStatusID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill merchandising rule approval status id failed", "error", err)
		failed++
	}
	if err := handOffPromotionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off promotion id failed", "error", err)
		failed++
	}
	if err := settleShipmentWorkflowsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle shipment workflows token failed", "error", err)
		failed++
	}
	if err := relayArticlesMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay articles message failed", "error", err)
		failed++
	}
	if err := copyPatientRatesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy patient rates id failed", "error", err)
		failed++
	}
	if err := mirrorOrderAmendmentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror order amendment id failed", "error", err)
		failed++
	}
	if err := handOffPaymentInstrumentCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off payment instrument code failed", "error", err)
		failed++
	}
	if err := exportPromotionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export promotion id failed", "error", err)
		failed++
	}
	if err := pushTenantID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push tenant id failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
