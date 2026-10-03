// Command storeops-backfill backfills storeops's records between the services that hold them.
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
	if err := mirrorCustomerSegmentReportName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror customer segment report name failed", "error", err)
		failed++
	}
	if err := backfillTenantUpdatesName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill tenant updates name failed", "error", err)
		failed++
	}
	if err := routeStockMovementWorkflowMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route stock movement workflow message failed", "error", err)
		failed++
	}
	if err := mirrorGiftCardsUri(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror gift cards uri failed", "error", err)
		failed++
	}
	if err := copyTelemetryReadingCalculationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy telemetry reading calculation id failed", "error", err)
		failed++
	}
	if err := propagatePaymentExpiryStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate payment expiry status failed", "error", err)
		failed++
	}
	if err := handOffMetricSeriesName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off metric series name failed", "error", err)
		failed++
	}
	if err := relayAccessPolicyID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay access policy id failed", "error", err)
		failed++
	}
	if err := exportPayRunNotes(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "export pay run notes failed", "error", err)
		failed++
	}
	if err := handOffUsageRecordMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off usage record message failed", "error", err)
		failed++
	}
	if err := copyDisputeLifecycleSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy dispute lifecycle subject failed", "error", err)
		failed++
	}
	if err := carryConversationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry conversation id failed", "error", err)
		failed++
	}
	if err := forwardGiftCardsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward gift cards message failed", "error", err)
		failed++
	}
	if err := routeDocumentID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route document id failed", "error", err)
		failed++
	}
	if err := forwardGiftCardBatchID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward gift card batch id failed", "error", err)
		failed++
	}
	if err := backfillMediaAssetStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill media asset status failed", "error", err)
		failed++
	}
	if err := propagateOrderAmendmentMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate order amendment message failed", "error", err)
		failed++
	}
	if err := carryDisputeCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry dispute code failed", "error", err)
		failed++
	}
	if err := replayTicketsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "replay tickets status failed", "error", err)
		failed++
	}
	if err := propagateMerchandisingRuleID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "propagate merchandising rule id failed", "error", err)
		failed++
	}
	if err := carryBuildingOptionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry building options id failed", "error", err)
		failed++
	}
	if err := forwardRouteMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward route message failed", "error", err)
		failed++
	}
	if err := handOffShipmentEligibilityID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off shipment eligibility id failed", "error", err)
		failed++
	}
	if err := settleBoxOfficeSalesCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle box office sales code failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
