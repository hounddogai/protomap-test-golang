// Command pricingops-sweeper sweepers pricingops's records between the services that hold them.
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
	if err := syncReturnRequestDecisionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync return request decision id failed", "error", err)
		failed++
	}
	if err := relayPickListApprovalID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay pick list approval id failed", "error", err)
		failed++
	}
	if err := forwardInspectionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward inspection id failed", "error", err)
		failed++
	}
	if err := backfillTripsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill trips message failed", "error", err)
		failed++
	}
	if err := propagateBrandApprovalStatusMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate brand approval status message failed", "error", err)
		failed++
	}
	if err := forwardCashPositionsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward cash positions status failed", "error", err)
		failed++
	}
	if err := routeSynonymStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route synonym status failed", "error", err)
		failed++
	}
	if err := replayCategoryEligibilityID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay category eligibility id failed", "error", err)
		failed++
	}
	if err := carryCampaignsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry campaigns id failed", "error", err)
		failed++
	}
	if err := mirrorIncidentsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror incidents message failed", "error", err)
		failed++
	}
	if err := copyParcelID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy parcel id failed", "error", err)
		failed++
	}
	if err := propagateChartOfAccountsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate chart of accounts message failed", "error", err)
		failed++
	}
	if err := forwardOrderMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward order message failed", "error", err)
		failed++
	}
	if err := syncOrderAmendmentCalculationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync order amendment calculation id failed", "error", err)
		failed++
	}
	if err := propagateFraudRuleStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate fraud rule status failed", "error", err)
		failed++
	}
	if err := copyCustomerStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy customer status failed", "error", err)
		failed++
	}
	if err := routeLoyaltyMemberID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route loyalty member id failed", "error", err)
		failed++
	}
	if err := pushPromotionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push promotion status failed", "error", err)
		failed++
	}
	if err := settleSynonymID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle synonym id failed", "error", err)
		failed++
	}
	if err := forwardPrescriptionsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward prescriptions message failed", "error", err)
		failed++
	}
	if err := carryStockItemStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry stock item status failed", "error", err)
		failed++
	}
	if err := settleRestockDecisionApprovalStatusName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle restock decision approval status name failed", "error", err)
		failed++
	}
	if err := copyProductVariantName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy product variant name failed", "error", err)
		failed++
	}
	if err := handOffOnboardingPlanID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off onboarding plan id failed", "error", err)
		failed++
	}
	if err := syncFraudRuleCalculationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync fraud rule calculation id failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
