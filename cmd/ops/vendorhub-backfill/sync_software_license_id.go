package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncSoftwareLicenseID reads acme.licensing.v1.SoftwareLicenseService/CloneSoftwareLicense and hands what it keeps to the sink of its kind.
func syncSoftwareLicenseID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := licensingv1.NewSoftwareLicenseServiceClient(conn)
	reply, err := reader.CloneSoftwareLicense(ctx, &licensingv1.CloneSoftwareLicenseRequest{RequestId: "default-sync-software-license-id"})
	if err != nil {
		return fmt.Errorf("acme.licensing.v1.SoftwareLicenseService/CloneSoftwareLicense: %w", err)
	}
	rec := syncSoftwareLicenseIDRecord{
		CorrelationID:     reply.GetResult().GetCorrelationId(),
		SoftwareLicenseID: text.Normalize(reply.GetSoftwareLicense().GetSoftwareLicenseId()),
		Status:            reply.GetResult().GetStatus(),
	}
	sinks := map[string]syncSoftwareLicenseIDDestination{
		"promotion-approval":         syncSoftwareLicenseIDPromotionApproval{client: promotionsv1.NewPromotionApprovalServiceClient(conn)},
		"points-ledger-approval":     syncSoftwareLicenseIDPointsLedgerApproval{client: loyaltyv1.NewPointsLedgerApprovalServiceClient(conn)},
		"tracking-event-calculation": syncSoftwareLicenseIDTrackingEventCalculation{client: shippingv1.NewTrackingEventCalculationServiceClient(conn)},
		"household-validation":       syncSoftwareLicenseIDHouseholdValidation{client: customersv1.NewHouseholdValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "household-validation" {
			continue
		}
		if err := sink.Apply(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// syncSoftwareLicenseIDDestination is where syncSoftwareLicenseID hands each record.
type syncSoftwareLicenseIDDestination interface {
	Apply(ctx context.Context, rec syncSoftwareLicenseIDRecord) error
}

// syncSoftwareLicenseIDRecord is what syncSoftwareLicenseID keeps of each CloneSoftwareLicense response.
type syncSoftwareLicenseIDRecord struct {
	CorrelationID     string
	SoftwareLicenseID string
	Status            string
}

// syncSoftwareLicenseIDPromotionApproval hands records to acme.promotions.v1.PromotionApprovalService.
type syncSoftwareLicenseIDPromotionApproval struct {
	client promotionsv1.PromotionApprovalServiceClient
}

func (s syncSoftwareLicenseIDPromotionApproval) Apply(ctx context.Context, rec syncSoftwareLicenseIDRecord) error {
	_, err := s.client.ListPendingPromotions(ctx, &promotionsv1.ListPendingPromotionsRequest{OrderBy: rec.SoftwareLicenseID, Page: &commonv1.PageRequest{PageToken: rec.Status}})
	return err
}

// syncSoftwareLicenseIDPointsLedgerApproval writes records to acme.loyalty.v1.PointsLedgerApprovalService.
type syncSoftwareLicenseIDPointsLedgerApproval struct {
	client loyaltyv1.PointsLedgerApprovalServiceClient
}

func (s syncSoftwareLicenseIDPointsLedgerApproval) Apply(ctx context.Context, rec syncSoftwareLicenseIDRecord) error {
	_, err := s.client.RejectPointsLedger(ctx, &loyaltyv1.RejectPointsLedgerRequest{Details: &loyaltyv1.RejectPointsLedgerRequest_Details{ApproverEmail: rec.SoftwareLicenseID}, PointsLedger: &loyaltyv1.PointsLedger{CurrencyCode: rec.CorrelationID}})
	return err
}

// syncSoftwareLicenseIDTrackingEventCalculation sends records to acme.shipping.v1.TrackingEventCalculationService.
type syncSoftwareLicenseIDTrackingEventCalculation struct {
	client shippingv1.TrackingEventCalculationServiceClient
}

func (s syncSoftwareLicenseIDTrackingEventCalculation) Apply(ctx context.Context, rec syncSoftwareLicenseIDRecord) error {
	_, err := s.client.RecalculateTrackingEvents(ctx, &shippingv1.RecalculateTrackingEventsRequest{Details: &shippingv1.RecalculateTrackingEventsRequest_Details{CurrencyCode: rec.SoftwareLicenseID}, TrackingEvent: &shippingv1.TrackingEvent{CorrelationId: rec.CorrelationID}})
	return err
}

// syncSoftwareLicenseIDHouseholdValidation writes records to acme.customers.v1.HouseholdValidationService.
type syncSoftwareLicenseIDHouseholdValidation struct {
	client customersv1.HouseholdValidationServiceClient
}

func (s syncSoftwareLicenseIDHouseholdValidation) Apply(ctx context.Context, rec syncSoftwareLicenseIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckHouseholdEligibility, &customersv1.CheckHouseholdEligibilityRequest{Reason: rec.CorrelationID, Household: &customersv1.Household{Name: rec.SoftwareLicenseID}, HouseholdId: rec.Status})
	return err
}
