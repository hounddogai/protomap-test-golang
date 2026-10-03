// Command replenishment-relay relays replenishment's records between the services that hold them.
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
	if err := replayCustomersMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay customers message failed", "error", err)
		failed++
	}
	if err := routeReviewModerationWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route review moderation workflow id failed", "error", err)
		failed++
	}
	if err := mirrorFuelCardsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror fuel cards id failed", "error", err)
		failed++
	}
	if err := mirrorLabelingTaskID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror labeling task id failed", "error", err)
		failed++
	}
	if err := copyTicketNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy ticket notes failed", "error", err)
		failed++
	}
	if err := replayCheckoutSessionWorkflowMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay checkout session workflow message failed", "error", err)
		failed++
	}
	if err := carryReplenishmentPlanRulesNumber(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry replenishment plan rules number failed", "error", err)
		failed++
	}
	if err := mirrorInspectionID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror inspection id failed", "error", err)
		failed++
	}
	if err := relayProductVariantName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay product variant name failed", "error", err)
		failed++
	}
	if err := relayDatasetID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay dataset id failed", "error", err)
		failed++
	}
	if err := routeEmployeesToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route employees token failed", "error", err)
		failed++
	}
	if err := mirrorCollectionApprovalStatusMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror collection approval status message failed", "error", err)
		failed++
	}
	if err := mirrorAttributeStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror attribute status failed", "error", err)
		failed++
	}
	if err := syncMetricSeriesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync metric series status failed", "error", err)
		failed++
	}
	if err := replayConsentRecordID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay consent record id failed", "error", err)
		failed++
	}
	if err := backfillAdmissionStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill admission status failed", "error", err)
		failed++
	}
	if err := copyWarehouseWorkflowMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy warehouse workflow message failed", "error", err)
		failed++
	}
	if err := pushAnomalyID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push anomaly id failed", "error", err)
		failed++
	}
	if err := exportPreferenceConflictMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export preference conflict message failed", "error", err)
		failed++
	}
	if err := propagateLoyaltyMemberCalculationStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate loyalty member calculation status failed", "error", err)
		failed++
	}
	if err := syncPaymentStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync payment status failed", "error", err)
		failed++
	}
	if err := propagateConcessionStandStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate concession stand status failed", "error", err)
		failed++
	}
	if err := copyDeliveryStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy delivery status failed", "error", err)
		failed++
	}
	if err := relayStockMovementApprovalStatusID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay stock movement approval status id failed", "error", err)
		failed++
	}
	if err := syncPayRunStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync pay run status failed", "error", err)
		failed++
	}
	if err := replayRewardMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay reward message failed", "error", err)
		failed++
	}
	if err := backfillDatasetID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill dataset id failed", "error", err)
		failed++
	}
	if err := routeTimesheetsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route timesheets token failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
