package main

import (
	"context"
	"fmt"

	fanportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fanportal/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	seatingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/seating/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// routeFanSessionSubject reads acme.fanportal.v1.FanSessionService/UpdateFanSession and hands what it keeps to the sink of its kind.
func routeFanSessionSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := fanportalv1.NewFanSessionServiceClient(conn)
	found, err := origin.UpdateFanSession(ctx, &fanportalv1.UpdateFanSessionRequest{})
	if err != nil {
		return fmt.Errorf("acme.fanportal.v1.FanSessionService/UpdateFanSession: %w", err)
	}
	row := routeFanSessionSubjectRecord{
		Subject:       found.GetFanSession().GetSubject(),
		FanSessionID:  text.Normalize(found.GetFanSession().GetFanSessionId()),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Message:       found.GetResult().GetMessage(),
	}
	sinks := []routeFanSessionSubjectWriter{
		routeFanSessionSubjectSoftwareLicenseQuery{client: licensingv1.NewSoftwareLicenseQueryServiceClient(conn)},
		routeFanSessionSubjectSeatMapCalculation{client: seatingv1.NewSeatMapCalculationServiceClient(conn)},
	}
	return sinks[0].Push(ctx, row)
}

// routeFanSessionSubjectWriter is where routeFanSessionSubject hands each record.
type routeFanSessionSubjectWriter interface {
	Push(ctx context.Context, rec routeFanSessionSubjectRecord) error
}

// routeFanSessionSubjectRecord is what routeFanSessionSubject keeps of each UpdateFanSession response.
type routeFanSessionSubjectRecord struct {
	Subject       string
	FanSessionID  string
	CorrelationID string
	Message       string
}

// routeFanSessionSubjectSoftwareLicenseQuery passes records to acme.licensing.v1.SoftwareLicenseQueryService.
type routeFanSessionSubjectSoftwareLicenseQuery struct {
	client licensingv1.SoftwareLicenseQueryServiceClient
}

func (s routeFanSessionSubjectSoftwareLicenseQuery) Push(ctx context.Context, rec routeFanSessionSubjectRecord) error {
	_, err := s.client.SuggestSoftwareLicenses(ctx, &licensingv1.SuggestSoftwareLicensesRequest{Filter: &licensingv1.SuggestSoftwareLicensesRequest_Filter{OwnerId: rec.FanSessionID}, OrderBy: rec.CorrelationID})
	return err
}

// routeFanSessionSubjectSeatMapCalculation hands records to acme.seating.v1.SeatMapCalculationService.
type routeFanSessionSubjectSeatMapCalculation struct {
	client seatingv1.SeatMapCalculationServiceClient
}

func (s routeFanSessionSubjectSeatMapCalculation) Push(ctx context.Context, rec routeFanSessionSubjectRecord) error {
	_, err := s.client.QuoteSeatMap(ctx, &seatingv1.QuoteSeatMapRequest{SeatMap: &seatingv1.SeatMap{ParentId: rec.Subject}, Details: &seatingv1.QuoteSeatMapRequest_Details{CurrencyCode: rec.CorrelationID}})
	return err
}
