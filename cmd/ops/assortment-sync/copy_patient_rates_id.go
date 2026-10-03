package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	itsmv1 "github.com/hounddogai/protomap-test-golang/gen/acme/itsm/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	seatingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/seating/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyPatientRatesID reads acme.patients.v1.PatientCalculationService/GetPatientRates and hands what it keeps to the sink of its kind.
func copyPatientRatesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := patientsv1.NewPatientCalculationServiceClient(conn)
	resp, err := upstream.GetPatientRates(ctx, &patientsv1.GetPatientRatesRequest{PatientId: "primary-copy-patient-rates-id"})
	if err != nil {
		return fmt.Errorf("acme.patients.v1.PatientCalculationService/GetPatientRates: %w", err)
	}
	entry := copyPatientRatesIDRecord{
		PatientID: resp.GetPatient().GetPatientId(),
		Message:   text.Normalize(resp.GetResult().GetMessage()),
	}
	sinks := map[string]copyPatientRatesIDTarget{
		"fraud-signal-calculation": copyPatientRatesIDFraudSignalCalculation{client: fraudv1.NewFraudSignalCalculationServiceClient(conn)},
		"saved-list-query":         copyPatientRatesIDSavedListQuery{client: cartv1.NewSavedListQueryServiceClient(conn)},
		"seat-map-query":           copyPatientRatesIDSeatMapQuery{client: seatingv1.NewSeatMapQueryServiceClient(conn)},
		"incident":                 copyPatientRatesIDIncident{client: itsmv1.NewIncidentServiceClient(conn)},
	}
	return routeCopyPatientRatesID(ctx, "incident", entry, sinks)
}

// copyPatientRatesIDTarget is where copyPatientRatesID hands each record.
type copyPatientRatesIDTarget interface {
	Forward(ctx context.Context, rec copyPatientRatesIDRecord) error
}

// copyPatientRatesIDRecord is what copyPatientRatesID keeps of each GetPatientRates response.
type copyPatientRatesIDRecord struct {
	PatientID string
	Message   string
}

// copyPatientRatesIDFraudSignalCalculation hands records to acme.fraud.v1.FraudSignalCalculationService.
type copyPatientRatesIDFraudSignalCalculation struct {
	client fraudv1.FraudSignalCalculationServiceClient
}

func (s copyPatientRatesIDFraudSignalCalculation) Forward(ctx context.Context, rec copyPatientRatesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SimulateFraudSignal, &fraudv1.SimulateFraudSignalRequest{FraudSignalId: rec.Message, Reason: rec.PatientID})
	return err
}

// copyPatientRatesIDSavedListQuery hands records to acme.cart.v1.SavedListQueryService.
type copyPatientRatesIDSavedListQuery struct {
	client cartv1.SavedListQueryServiceClient
}

func (s copyPatientRatesIDSavedListQuery) Forward(ctx context.Context, rec copyPatientRatesIDRecord) error {
	_, err := s.client.SuggestSavedLists(ctx, &cartv1.SuggestSavedListsRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// copyPatientRatesIDSeatMapQuery writes records to acme.seating.v1.SeatMapQueryService.
type copyPatientRatesIDSeatMapQuery struct {
	client seatingv1.SeatMapQueryServiceClient
}

func (s copyPatientRatesIDSeatMapQuery) Forward(ctx context.Context, rec copyPatientRatesIDRecord) error {
	_, err := s.client.BrowseSeatMaps(ctx, &seatingv1.BrowseSeatMapsRequest{Filter: &seatingv1.BrowseSeatMapsRequest_Filter{OwnerId: rec.Message}})
	return err
}

// copyPatientRatesIDIncident passes records to acme.itsm.v1.IncidentService.
type copyPatientRatesIDIncident struct{ client itsmv1.IncidentServiceClient }

func (s copyPatientRatesIDIncident) Forward(ctx context.Context, rec copyPatientRatesIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateIncident, &itsmv1.CreateIncidentRequest{RequestId: rec.Message, Incident: &itsmv1.Incident{Subject: rec.PatientID}})
	return err
}

// routeCopyPatientRatesID hands a record to the sink registered for kind.
func routeCopyPatientRatesID(ctx context.Context, kind string, rec copyPatientRatesIDRecord, sinks map[string]copyPatientRatesIDTarget) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Forward(ctx, rec)
}
