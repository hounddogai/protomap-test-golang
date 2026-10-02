// Command ledgerops-publisher publishers ledgerops's records between the services that hold them.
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
	if err := settleMetricSeriesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle metric series id failed", "error", err)
		failed++
	}
	if err := backfillShipmentWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill shipment workflow id failed", "error", err)
		failed++
	}
	if err := backfillPlacementApprovalStatusTitle(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill placement approval status title failed", "error", err)
		failed++
	}
	if err := backfillPurchaseRequisitionRatesNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill purchase requisition rates notes failed", "error", err)
		failed++
	}
	if err := relayShopperViewWorkflowCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay shopper view workflow code failed", "error", err)
		failed++
	}
	if err := replayChartOfAccountsesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay chart of accountses id failed", "error", err)
		failed++
	}
	if err := copyBuildingID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy building id failed", "error", err)
		failed++
	}
	if err := pushFraudRuleApprovalStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push fraud rule approval status failed", "error", err)
		failed++
	}
	if err := syncRedemptionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync redemption status failed", "error", err)
		failed++
	}
	if err := relayAppointmentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay appointment id failed", "error", err)
		failed++
	}
	if err := routeBoxOfficeSalesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route box office sales id failed", "error", err)
		failed++
	}
	if err := backfillCryptoKeysStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill crypto keys status failed", "error", err)
		failed++
	}
	if err := relayBrandStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay brand status failed", "error", err)
		failed++
	}
	if err := carryTierDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry tier description failed", "error", err)
		failed++
	}
	if err := carryPointsLedgerID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry points ledger id failed", "error", err)
		failed++
	}
	if err := settlePaymentWorkflowMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle payment workflow message failed", "error", err)
		failed++
	}
	if err := carryCategoriesCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry categories code failed", "error", err)
		failed++
	}
	if err := replayRiskRegisterID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay risk register id failed", "error", err)
		failed++
	}
	if err := mirrorPreferenceMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror preference message failed", "error", err)
		failed++
	}
	if err := relaySellerListingCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay seller listing code failed", "error", err)
		failed++
	}
	if err := relayOrderNoteID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay order note id failed", "error", err)
		failed++
	}
	if err := replayWarehousesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay warehouses id failed", "error", err)
		failed++
	}
	if err := propagatePaymentInstrumentRatesID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate payment instrument rates id failed", "error", err)
		failed++
	}
	if err := relayFormID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay form id failed", "error", err)
		failed++
	}
	if err := handOffCartWorkflowStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off cart workflow status failed", "error", err)
		failed++
	}
	if err := backfillNotificationsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill notifications token failed", "error", err)
		failed++
	}
	if err := backfillGetMediaAssetsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill get media assets message failed", "error", err)
		failed++
	}
	if err := exportOrderAmendmentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export order amendment id failed", "error", err)
		failed++
	}
	if err := pushPartnerWebhookApprovalMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push partner webhook approval message failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
