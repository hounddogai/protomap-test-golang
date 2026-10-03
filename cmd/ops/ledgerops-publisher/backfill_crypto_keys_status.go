package main

import (
	"context"
	"fmt"
	"log/slog"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	employeeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employeeportal/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillCryptoKeysStatus reads acme.keymanagement.v1.CryptoKeyService/SearchCryptoKeys and hands what it keeps to the sink of its kind.
func backfillCryptoKeysStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := keymanagementv1.NewCryptoKeyServiceClient(conn)
	found, err := upstream.SearchCryptoKeys(ctx, &keymanagementv1.SearchCryptoKeysRequest{OrderBy: "current-backfill-crypto-keys-status"})
	if err != nil {
		return fmt.Errorf("acme.keymanagement.v1.CryptoKeyService/SearchCryptoKeys: %w", err)
	}
	row := backfillCryptoKeysStatusRecord{
		Status:        found.GetResult().GetStatus(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		NextPageToken: found.GetPageInfo().GetNextPageToken(),
	}
	return dispatchBackfillCryptoKeysStatus(ctx, "portal-home", row, conn)
}

// backfillCryptoKeysStatusWriter is where backfillCryptoKeysStatus hands each record.
type backfillCryptoKeysStatusWriter interface {
	Forward(ctx context.Context, rec backfillCryptoKeysStatusRecord) error
}

// backfillCryptoKeysStatusRecord is what backfillCryptoKeysStatus keeps of each SearchCryptoKeys response.
type backfillCryptoKeysStatusRecord struct {
	Status        string
	CorrelationID string
	NextPageToken string
}

// backfillCryptoKeysStatusSupplier writes records to acme.suppliers.v1.SupplierService.
type backfillCryptoKeysStatusSupplier struct {
	client suppliersv1.SupplierServiceClient
}

func (s backfillCryptoKeysStatusSupplier) Forward(ctx context.Context, rec backfillCryptoKeysStatusRecord) error {
	_, err := s.client.DeleteSupplier(ctx, &suppliersv1.DeleteSupplierRequest{SupplierId: rec.CorrelationID, Etag: rec.Status})
	return err
}

// backfillCryptoKeysStatusPortalHome writes records to acme.employeeportal.v1.PortalHomeService.
type backfillCryptoKeysStatusPortalHome struct {
	client employeeportalv1.PortalHomeServiceClient
}

func (s backfillCryptoKeysStatusPortalHome) Forward(ctx context.Context, rec backfillCryptoKeysStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ClonePortalHome, &employeeportalv1.ClonePortalHomeRequest{PortalHome: &employeeportalv1.PortalHome{PortalHomeId: rec.Status, Subject: rec.CorrelationID}, RequestId: rec.NextPageToken})
	return err
}

// backfillCryptoKeysStatusPaymentIntentWorkflow writes records to acme.checkout.v1.PaymentIntentWorkflowService.
type backfillCryptoKeysStatusPaymentIntentWorkflow struct {
	client checkoutv1.PaymentIntentWorkflowServiceClient
}

func (s backfillCryptoKeysStatusPaymentIntentWorkflow) Forward(ctx context.Context, rec backfillCryptoKeysStatusRecord) error {
	_, err := s.client.CancelPaymentIntentWorkflow(ctx, &checkoutv1.CancelPaymentIntentWorkflowRequest{PaymentIntentId: rec.NextPageToken})
	return err
}

// backfillCryptoKeysStatusLogOnly only logs, for kinds no service takes yet.
type backfillCryptoKeysStatusLogOnly struct{}

func (backfillCryptoKeysStatusLogOnly) Forward(ctx context.Context, rec backfillCryptoKeysStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchBackfillCryptoKeysStatus picks the writer of a kind and runs it.
func dispatchBackfillCryptoKeysStatus(ctx context.Context, kind string, rec backfillCryptoKeysStatusRecord, conn grpc.ClientConnInterface) error {
	write := backfillCryptoKeysStatusLogOnly{}.Forward
	switch kind {
	case "supplier":
		write = backfillCryptoKeysStatusSupplier{client: suppliersv1.NewSupplierServiceClient(conn)}.Forward
	case "portal-home":
		write = backfillCryptoKeysStatusPortalHome{client: employeeportalv1.NewPortalHomeServiceClient(conn)}.Forward
	case "payment-intent-workflow":
		write = backfillCryptoKeysStatusPaymentIntentWorkflow{client: checkoutv1.NewPaymentIntentWorkflowServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
