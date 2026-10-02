// Command storeops-sync syncs storeops's records between the services that hold them.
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
	if err := copyPartnerOrderApprovalNumber(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy partner order approval number failed", "error", err)
		failed++
	}
	if err := routeMediaAssetsStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route media assets status failed", "error", err)
		failed++
	}
	if err := routeRiskAssessmentWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route risk assessment workflow id failed", "error", err)
		failed++
	}
	if err := pushPendingPickListsMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push pending pick lists message failed", "error", err)
		failed++
	}
	if err := copySellerScorecardRatesStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy seller scorecard rates status failed", "error", err)
		failed++
	}
	if err := syncJobOpeningStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync job opening status failed", "error", err)
		failed++
	}
	if err := carryParcelName(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry parcel name failed", "error", err)
		failed++
	}
	if err := pushSellerScorecardReportsToken(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push seller scorecard reports token failed", "error", err)
		failed++
	}
	if err := pushAPICredentialVersionsID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push api credential versions id failed", "error", err)
		failed++
	}
	if err := routeStorefrontSessionWorkflowStatus(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "route storefront session workflow status failed", "error", err)
		failed++
	}
	if err := mirrorGiftCardTransactionMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror gift card transaction message failed", "error", err)
		failed++
	}
	if err := handOffRiskRegisterID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "hand off risk register id failed", "error", err)
		failed++
	}
	if err := relayCustomerSegmentImportColumnsDescription(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "relay customer segment import columns description failed", "error", err)
		failed++
	}
	if err := backfillSearchIndexID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "backfill search index id failed", "error", err)
		failed++
	}
	if err := forwardConsentRecordApprovalID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "forward consent record approval id failed", "error", err)
		failed++
	}
	if err := carryShopperViewEventsCode(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "carry shopper view events code failed", "error", err)
		failed++
	}
	if err := settleReturnLabelWorkflowID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle return label workflow id failed", "error", err)
		failed++
	}
	if err := pushSellerID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push seller id failed", "error", err)
		failed++
	}
	if err := copyFulfillmentExceptionMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "copy fulfillment exception message failed", "error", err)
		failed++
	}
	if err := syncLabelingTaskSubject(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "sync labeling task subject failed", "error", err)
		failed++
	}
	if err := mirrorBackorderMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror backorder message failed", "error", err)
		failed++
	}
	if err := pushCarePlanMessage(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "push care plan message failed", "error", err)
		failed++
	}
	if err := settleRouteID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "settle route id failed", "error", err)
		failed++
	}
	if err := mirrorCampaignCalculationID(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror campaign calculation id failed", "error", err)
		failed++
	}
	if err := mirrorTrackingEventCalculationKind(ctx, conn); err != nil {
		slog.ErrorContext(ctx, "mirror tracking event calculation kind failed", "error", err)
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}
