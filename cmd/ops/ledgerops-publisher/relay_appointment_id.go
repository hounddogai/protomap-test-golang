package main

import (
	"context"
	"fmt"

	appointmentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/appointments/v1"
	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayAppointmentID reads acme.appointments.v1.AppointmentService/UpdateAppointment and hands what it keeps to the sink of its kind.
func relayAppointmentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := appointmentsv1.NewAppointmentServiceClient(conn)
	found, err := source.UpdateAppointment(ctx, &appointmentsv1.UpdateAppointmentRequest{})
	if err != nil {
		return fmt.Errorf("acme.appointments.v1.AppointmentService/UpdateAppointment: %w", err)
	}
	record := relayAppointmentIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		AppointmentID: found.GetAppointment().GetAppointmentId(),
		Title:         text.Normalize(found.GetAppointment().GetTitle()),
		Message:       found.GetResult().GetMessage(),
	}
	registry := map[string]relayAppointmentIDSink{}
	for _, entry := range []struct {
		kind string
		sink relayAppointmentIDSink
	}{
		{"currency-rate-lifecycle", relayAppointmentIDCurrencyRateLifecycle{client: pricingv1.NewCurrencyRateLifecycleServiceClient(conn)}},
		{"audience", relayAppointmentIDAudience{client: audiencesv1.NewAudienceServiceClient(conn)}},
		{"payout-lifecycle", relayAppointmentIDPayoutLifecycle{client: paymentsv1.NewPayoutLifecycleServiceClient(conn)}},
		{"collection-case-query", relayAppointmentIDCollectionCaseQuery{client: collectionsv1.NewCollectionCaseQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["audience"].Push(ctx, record)
}

// relayAppointmentIDSink is where relayAppointmentID hands each record.
type relayAppointmentIDSink interface {
	Push(ctx context.Context, rec relayAppointmentIDRecord) error
}

// relayAppointmentIDRecord is what relayAppointmentID keeps of each UpdateAppointment response.
type relayAppointmentIDRecord struct {
	CorrelationID string
	AppointmentID string
	Title         string
	Message       string
}

// relayAppointmentIDCurrencyRateLifecycle hands records to acme.pricing.v1.CurrencyRateLifecycleService.
type relayAppointmentIDCurrencyRateLifecycle struct {
	client pricingv1.CurrencyRateLifecycleServiceClient
}

func (s relayAppointmentIDCurrencyRateLifecycle) Push(ctx context.Context, rec relayAppointmentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ReinstateCurrencyRate, &pricingv1.ReinstateCurrencyRateRequest{Reason: rec.CorrelationID, Details: &pricingv1.ReinstateCurrencyRateRequest_Details{ReasonCode: rec.AppointmentID}, CurrencyRateId: rec.Message})
	return err
}

// relayAppointmentIDAudience passes records to acme.audiences.v1.AudienceService.
type relayAppointmentIDAudience struct {
	client audiencesv1.AudienceServiceClient
}

func (s relayAppointmentIDAudience) Push(ctx context.Context, rec relayAppointmentIDRecord) error {
	_, err := s.client.UpdateAudience(ctx, &audiencesv1.UpdateAudienceRequest{Audience: &audiencesv1.Audience{Name: rec.Message, AudienceId: rec.Title}})
	return err
}

// relayAppointmentIDPayoutLifecycle writes records to acme.payments.v1.PayoutLifecycleService.
type relayAppointmentIDPayoutLifecycle struct {
	client paymentsv1.PayoutLifecycleServiceClient
}

func (s relayAppointmentIDPayoutLifecycle) Push(ctx context.Context, rec relayAppointmentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuspendPayout, &paymentsv1.SuspendPayoutRequest{Reason: rec.AppointmentID, Details: &paymentsv1.SuspendPayoutRequest_Details{ReasonCode: rec.CorrelationID}})
	return err
}

// relayAppointmentIDCollectionCaseQuery passes records to acme.collections.v1.CollectionCaseQueryService.
type relayAppointmentIDCollectionCaseQuery struct {
	client collectionsv1.CollectionCaseQueryServiceClient
}

func (s relayAppointmentIDCollectionCaseQuery) Push(ctx context.Context, rec relayAppointmentIDRecord) error {
	_, err := s.client.CountCollectionCases(ctx, &collectionsv1.CountCollectionCasesRequest{Filter: &collectionsv1.CountCollectionCasesRequest_Filter{Query: rec.CorrelationID}, Page: &commonv1.PageRequest{PageToken: rec.Message}, OrderBy: rec.Title})
	return err
}
