package main

import (
	"context"
	"fmt"

	appointmentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/appointments/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	ratelimitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ratelimiting/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayAppointmentsToken reads acme.appointments.v1.AppointmentService/ListAppointments and hands what it keeps to the sink of its kind.
func replayAppointmentsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := appointmentsv1.NewAppointmentServiceClient(conn)
	found, err := origin.ListAppointments(ctx, &appointmentsv1.ListAppointmentsRequest{OrderBy: "primary-replay-appointments-token"})
	if err != nil {
		return fmt.Errorf("acme.appointments.v1.AppointmentService/ListAppointments: %w", err)
	}
	entry := replayAppointmentsTokenRecord{
		NextPageToken: found.GetPageInfo().GetNextPageToken(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Status:        found.GetResult().GetStatus(),
	}
	sinks := map[string]replayAppointmentsTokenDestination{
		"attribute-lifecycle":       replayAppointmentsTokenAttributeLifecycle{client: catalogv1.NewAttributeLifecycleServiceClient(conn)},
		"rate-limit-query":          replayAppointmentsTokenRateLimitQuery{client: ratelimitingv1.NewRateLimitQueryServiceClient(conn)},
		"order-amendment-lifecycle": replayAppointmentsTokenOrderAmendmentLifecycle{client: ordersv1.NewOrderAmendmentLifecycleServiceClient(conn)},
	}
	return routeReplayAppointmentsToken(ctx, "attribute-lifecycle", entry, sinks)
}

// replayAppointmentsTokenDestination is where replayAppointmentsToken hands each record.
type replayAppointmentsTokenDestination interface {
	Apply(ctx context.Context, rec replayAppointmentsTokenRecord) error
}

// replayAppointmentsTokenRecord is what replayAppointmentsToken keeps of each ListAppointments response.
type replayAppointmentsTokenRecord struct {
	NextPageToken string
	CorrelationID string
	Status        string
}

// replayAppointmentsTokenAttributeLifecycle hands records to acme.catalog.v1.AttributeLifecycleService.
type replayAppointmentsTokenAttributeLifecycle struct {
	client catalogv1.AttributeLifecycleServiceClient
}

func (s replayAppointmentsTokenAttributeLifecycle) Apply(ctx context.Context, rec replayAppointmentsTokenRecord) error {
	_, err := s.client.ExpireAttribute(ctx, &catalogv1.ExpireAttributeRequest{Reason: rec.NextPageToken, AttributeId: rec.CorrelationID})
	return err
}

// replayAppointmentsTokenRateLimitQuery writes records to acme.ratelimiting.v1.RateLimitQueryService.
type replayAppointmentsTokenRateLimitQuery struct {
	client ratelimitingv1.RateLimitQueryServiceClient
}

func (s replayAppointmentsTokenRateLimitQuery) Apply(ctx context.Context, rec replayAppointmentsTokenRecord) error {
	_, err := s.client.BrowseRateLimits(ctx, &ratelimitingv1.BrowseRateLimitsRequest{Filter: &ratelimitingv1.BrowseRateLimitsRequest_Filter{Query: rec.CorrelationID}})
	return err
}

// replayAppointmentsTokenOrderAmendmentLifecycle passes records to acme.orders.v1.OrderAmendmentLifecycleService.
type replayAppointmentsTokenOrderAmendmentLifecycle struct {
	client ordersv1.OrderAmendmentLifecycleServiceClient
}

func (s replayAppointmentsTokenOrderAmendmentLifecycle) Apply(ctx context.Context, rec replayAppointmentsTokenRecord) error {
	_, err := s.client.GetOrderAmendmentLifecycle(ctx, &ordersv1.GetOrderAmendmentLifecycleRequest{OrderAmendmentId: rec.NextPageToken})
	return err
}

// routeReplayAppointmentsToken hands a record to the sink registered for kind.
func routeReplayAppointmentsToken(ctx context.Context, kind string, rec replayAppointmentsTokenRecord, sinks map[string]replayAppointmentsTokenDestination) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Apply(ctx, rec)
}
