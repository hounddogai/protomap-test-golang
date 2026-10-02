package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	seatingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/seating/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// propagateSeatMapsID reads acme.seating.v1.SeatMapQueryService/SummarizeSeatMaps and hands what it keeps to the sink of its kind.
func propagateSeatMapsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := seatingv1.NewSeatMapQueryServiceClient(conn)
	reply, err := reader.SummarizeSeatMaps(ctx, &seatingv1.SummarizeSeatMapsRequest{SeatMapId: "live-propagate-seat-maps-id"})
	if err != nil {
		return fmt.Errorf("acme.seating.v1.SeatMapQueryService/SummarizeSeatMaps: %w", err)
	}
	record := propagateSeatMapsIDRecord{
		ReportID:    reply.GetReportId(),
		Timezone:    reply.GetPeriod().GetTimezone(),
		DownloadUri: reply.GetDownloadUri(),
		Status:      text.Normalize(reply.GetResult().GetStatus()),
	}
	registry := map[string]propagateSeatMapsIDDestination{}
	for _, entry := range []struct {
		kind string
		sink propagateSeatMapsIDDestination
	}{
		{"seller-calculation", propagateSeatMapsIDSellerCalculation{client: sellersv1.NewSellerCalculationServiceClient(conn)}},
		{"household-validation", propagateSeatMapsIDHouseholdValidation{client: customersv1.NewHouseholdValidationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["seller-calculation"].Deliver(ctx, record)
}

// propagateSeatMapsIDDestination is where propagateSeatMapsID hands each record.
type propagateSeatMapsIDDestination interface {
	Deliver(ctx context.Context, rec propagateSeatMapsIDRecord) error
}

// propagateSeatMapsIDRecord is what propagateSeatMapsID keeps of each SummarizeSeatMaps response.
type propagateSeatMapsIDRecord struct {
	ReportID    string
	Timezone    string
	DownloadUri string
	Status      string
}

// propagateSeatMapsIDSellerCalculation passes records to acme.sellers.v1.SellerCalculationService.
type propagateSeatMapsIDSellerCalculation struct {
	client sellersv1.SellerCalculationServiceClient
}

func (s propagateSeatMapsIDSellerCalculation) Deliver(ctx context.Context, rec propagateSeatMapsIDRecord) error {
	_, err := s.client.EstimateSeller(ctx, &sellersv1.EstimateSellerRequest{SellerId: rec.ReportID})
	return err
}

// propagateSeatMapsIDHouseholdValidation sends records to acme.customers.v1.HouseholdValidationService.
type propagateSeatMapsIDHouseholdValidation struct {
	client customersv1.HouseholdValidationServiceClient
}

func (s propagateSeatMapsIDHouseholdValidation) Deliver(ctx context.Context, rec propagateSeatMapsIDRecord) error {
	_, err := s.client.PreviewHousehold(ctx, &customersv1.PreviewHouseholdRequest{Household: &customersv1.Household{HouseholdId: rec.DownloadUri, Name: rec.Status}, Reason: rec.ReportID})
	return err
}
