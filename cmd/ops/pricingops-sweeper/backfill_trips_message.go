package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	travelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/travel/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillTripsMessage reads acme.travel.v1.TripQueryService/SuggestTrips and hands what it keeps to the sink of its kind.
func backfillTripsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := travelv1.NewTripQueryServiceClient(conn)
	resp, err := reader.SuggestTrips(ctx, &travelv1.SuggestTripsRequest{OrderBy: "default-backfill-trips-message"})
	if err != nil {
		return fmt.Errorf("acme.travel.v1.TripQueryService/SuggestTrips: %w", err)
	}
	row := backfillTripsMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
	}
	sinks := []backfillTripsMessageWriter{
		backfillTripsMessageAPICredentialHistory{client: identityv1.NewApiCredentialHistoryServiceClient(conn)},
		backfillTripsMessageSecret{client: secretsv1.NewSecretServiceClient(conn)},
		backfillTripsMessageSupplierQuery{client: suppliersv1.NewSupplierQueryServiceClient(conn)},
	}
	return sinks[1].Push(ctx, row)
}

// backfillTripsMessageWriter is where backfillTripsMessage hands each record.
type backfillTripsMessageWriter interface {
	Push(ctx context.Context, rec backfillTripsMessageRecord) error
}

// backfillTripsMessageRecord is what backfillTripsMessage keeps of each SuggestTrips response.
type backfillTripsMessageRecord struct {
	Message       string
	CorrelationID string
}

// backfillTripsMessageAPICredentialHistory writes records to acme.identity.v1.ApiCredentialHistoryService.
type backfillTripsMessageAPICredentialHistory struct {
	client identityv1.ApiCredentialHistoryServiceClient
}

func (s backfillTripsMessageAPICredentialHistory) Push(ctx context.Context, rec backfillTripsMessageRecord) error {
	_, err := s.client.PruneApiCredentialVersions(ctx, &identityv1.PruneApiCredentialVersionsRequest{Etag: rec.CorrelationID, ApiCredentialId: rec.Message})
	return err
}

// backfillTripsMessageSecret sends records to acme.secrets.v1.SecretService.
type backfillTripsMessageSecret struct{ client secretsv1.SecretServiceClient }

func (s backfillTripsMessageSecret) Push(ctx context.Context, rec backfillTripsMessageRecord) error {
	_, err := s.client.GetSecret(ctx, &secretsv1.GetSecretRequest{SecretId: rec.CorrelationID})
	return err
}

// backfillTripsMessageSupplierQuery passes records to acme.suppliers.v1.SupplierQueryService.
type backfillTripsMessageSupplierQuery struct {
	client suppliersv1.SupplierQueryServiceClient
}

func (s backfillTripsMessageSupplierQuery) Push(ctx context.Context, rec backfillTripsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekSupplier, &suppliersv1.PeekSupplierRequest{SupplierId: rec.Message})
	return err
}
