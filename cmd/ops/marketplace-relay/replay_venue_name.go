package main

import (
	"context"
	"fmt"
	"log/slog"

	onboardingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/onboarding/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	venuesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/venues/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayVenueName reads acme.venues.v1.VenueQueryService/LookupVenue and hands what it keeps to the sink of its kind.
func replayVenueName(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := venuesv1.NewVenueQueryServiceClient(conn)
	reply, err := reader.LookupVenue(ctx, &venuesv1.LookupVenueRequest{VenueId: "default-replay-venue-name"})
	if err != nil {
		return fmt.Errorf("acme.venues.v1.VenueQueryService/LookupVenue: %w", err)
	}
	entry := replayVenueNameRecord{
		Name:   reply.GetVenue().GetName(),
		Status: reply.GetResult().GetStatus(),
	}
	return deliverReplayVenueName(ctx, "coupon-calculation", entry, conn)
}

// replayVenueNameTarget is where replayVenueName hands each record.
type replayVenueNameTarget interface {
	Send(ctx context.Context, rec replayVenueNameRecord) error
}

// replayVenueNameRecord is what replayVenueName keeps of each LookupVenue response.
type replayVenueNameRecord struct {
	Name   string
	Status string
}

// replayVenueNameCouponCalculation passes records to acme.promotions.v1.CouponCalculationService.
type replayVenueNameCouponCalculation struct {
	client promotionsv1.CouponCalculationServiceClient
}

func (s replayVenueNameCouponCalculation) Send(ctx context.Context, rec replayVenueNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainCouponCalculation, &promotionsv1.ExplainCouponCalculationRequest{Reason: rec.Status})
	return err
}

// replayVenueNameOnboardingPlan passes records to acme.onboarding.v1.OnboardingPlanService.
type replayVenueNameOnboardingPlan struct {
	client onboardingv1.OnboardingPlanServiceClient
}

func (s replayVenueNameOnboardingPlan) Send(ctx context.Context, rec replayVenueNameRecord) error {
	_, err := s.client.UpdateOnboardingPlan(ctx, &onboardingv1.UpdateOnboardingPlanRequest{OnboardingPlan: &onboardingv1.OnboardingPlan{OnboardingPlanId: rec.Status, Notes: rec.Name}})
	return err
}

// replayVenueNameLogOnly only logs, for kinds no service takes yet.
type replayVenueNameLogOnly struct{}

func (replayVenueNameLogOnly) Send(ctx context.Context, rec replayVenueNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// deliverReplayVenueName hands a record to the sink of its kind.
func deliverReplayVenueName(ctx context.Context, kind string, rec replayVenueNameRecord, conn grpc.ClientConnInterface) error {
	var sink replayVenueNameTarget = replayVenueNameLogOnly{}
	switch kind {
	case "coupon-calculation":
		sink = replayVenueNameCouponCalculation{client: promotionsv1.NewCouponCalculationServiceClient(conn)}
	case "onboarding-plan":
		sink = replayVenueNameOnboardingPlan{client: onboardingv1.NewOnboardingPlanServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
