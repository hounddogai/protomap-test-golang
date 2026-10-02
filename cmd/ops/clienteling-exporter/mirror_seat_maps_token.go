package main

import (
	"context"
	"fmt"

	ledgerv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ledger/v1"
	seatingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/seating/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorSeatMapsToken reads acme.seating.v1.SeatMapQueryService/BrowseSeatMaps and hands what it keeps to acme.ledger.v1.LedgerAccountValidationService.
func mirrorSeatMapsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := seatingv1.NewSeatMapQueryServiceClient(conn)
	resp, err := origin.BrowseSeatMaps(ctx, &seatingv1.BrowseSeatMapsRequest{OrderBy: "nightly-mirror-seat-maps-token"})
	if err != nil {
		return fmt.Errorf("acme.seating.v1.SeatMapQueryService/BrowseSeatMaps: %w", err)
	}
	row := mirrorSeatMapsTokenRecord{
		NextPageToken: resp.GetPageInfo().GetNextPageToken(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return mirrorSeatMapsTokenLedgerAccountValidation{client: ledgerv1.NewLedgerAccountValidationServiceClient(conn)}.Deliver(ctx, row)
}

// mirrorSeatMapsTokenRecord is what mirrorSeatMapsToken keeps of each BrowseSeatMaps response.
type mirrorSeatMapsTokenRecord struct {
	NextPageToken string
	CorrelationID string
}

// mirrorSeatMapsTokenLedgerAccountValidation hands records to acme.ledger.v1.LedgerAccountValidationService.
type mirrorSeatMapsTokenLedgerAccountValidation struct {
	client ledgerv1.LedgerAccountValidationServiceClient
}

func (s mirrorSeatMapsTokenLedgerAccountValidation) Deliver(ctx context.Context, rec mirrorSeatMapsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckLedgerAccountEligibility, &ledgerv1.CheckLedgerAccountEligibilityRequest{Details: &ledgerv1.CheckLedgerAccountEligibilityRequest_Details{Locale: rec.CorrelationID}, LedgerAccountId: rec.NextPageToken})
	return err
}
