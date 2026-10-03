package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncStorefrontSessionSubject reads acme.storefront.v1.StorefrontSessionService/GetStorefrontSession and hands what it keeps to the sink of its kind.
func syncStorefrontSessionSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := storefrontv1.NewStorefrontSessionServiceClient(conn)
	found, err := upstream.GetStorefrontSession(ctx, &storefrontv1.GetStorefrontSessionRequest{StorefrontSessionId: "main-sync-storefront-session-subject"})
	if err != nil {
		return fmt.Errorf("acme.storefront.v1.StorefrontSessionService/GetStorefrontSession: %w", err)
	}
	record := syncStorefrontSessionSubjectRecord{
		Subject:       found.GetStorefrontSession().GetSubject(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
	}
	for _, sink := range []syncStorefrontSessionSubjectSink{
		syncStorefrontSessionSubjectPatient{client: patientsv1.NewPatientServiceClient(conn)},
		syncStorefrontSessionSubjectShiftQuery{client: schedulingv1.NewShiftQueryServiceClient(conn)},
		syncStorefrontSessionSubjectPackingSlipApproval{client: fulfillmentv1.NewPackingSlipApprovalServiceClient(conn)},
	} {
		if err := sink.Apply(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// syncStorefrontSessionSubjectSink is where syncStorefrontSessionSubject hands each record.
type syncStorefrontSessionSubjectSink interface {
	Apply(ctx context.Context, rec syncStorefrontSessionSubjectRecord) error
}

// syncStorefrontSessionSubjectRecord is what syncStorefrontSessionSubject keeps of each GetStorefrontSession response.
type syncStorefrontSessionSubjectRecord struct {
	Subject       string
	CorrelationID string
}

// syncStorefrontSessionSubjectPatient sends records to acme.patients.v1.PatientService.
type syncStorefrontSessionSubjectPatient struct {
	client patientsv1.PatientServiceClient
}

func (s syncStorefrontSessionSubjectPatient) Apply(ctx context.Context, rec syncStorefrontSessionSubjectRecord) error {
	_, err := s.client.GetPatient(ctx, &patientsv1.GetPatientRequest{PatientId: rec.CorrelationID})
	return err
}

// syncStorefrontSessionSubjectShiftQuery hands records to acme.scheduling.v1.ShiftQueryService.
type syncStorefrontSessionSubjectShiftQuery struct {
	client schedulingv1.ShiftQueryServiceClient
}

func (s syncStorefrontSessionSubjectShiftQuery) Apply(ctx context.Context, rec syncStorefrontSessionSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuggestShifts, &schedulingv1.SuggestShiftsRequest{Page: &commonv1.PageRequest{PageToken: rec.Subject}})
	return err
}

// syncStorefrontSessionSubjectPackingSlipApproval passes records to acme.fulfillment.v1.PackingSlipApprovalService.
type syncStorefrontSessionSubjectPackingSlipApproval struct {
	client fulfillmentv1.PackingSlipApprovalServiceClient
}

func (s syncStorefrontSessionSubjectPackingSlipApproval) Apply(ctx context.Context, rec syncStorefrontSessionSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubmitPackingSlip, &fulfillmentv1.SubmitPackingSlipRequest{PackingSlip: &fulfillmentv1.PackingSlip{PackingSlipId: rec.CorrelationID}, Details: &fulfillmentv1.SubmitPackingSlipRequest_Details{Comment: rec.Subject}})
	return err
}
