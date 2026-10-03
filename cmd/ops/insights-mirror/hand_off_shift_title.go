package main

import (
	"context"
	"fmt"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	personalizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/personalization/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffShiftTitle reads acme.scheduling.v1.ShiftService/CreateShift and hands what it keeps to the sink of its kind.
func handOffShiftTitle(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := schedulingv1.NewShiftServiceClient(conn)
	reply, err := source.CreateShift(ctx, &schedulingv1.CreateShiftRequest{RequestId: "default-hand-off-shift-title"})
	if err != nil {
		return fmt.Errorf("acme.scheduling.v1.ShiftService/CreateShift: %w", err)
	}
	record := handOffShiftTitleRecord{
		Title:   reply.GetShift().GetTitle(),
		ShiftID: text.Normalize(reply.GetShift().GetShiftId()),
	}
	for _, sink := range []handOffShiftTitleDestination{
		handOffShiftTitleSupplierQuery{client: suppliersv1.NewSupplierQueryServiceClient(conn)},
		handOffShiftTitleUsageRecordValidation{client: subscriptionsv1.NewUsageRecordValidationServiceClient(conn)},
		handOffShiftTitleAccessPolicyValidation{client: authorizationv1.NewAccessPolicyValidationServiceClient(conn)},
		handOffShiftTitleProfile{client: personalizationv1.NewProfileServiceClient(conn)},
	} {
		if err := sink.Forward(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// handOffShiftTitleDestination is where handOffShiftTitle hands each record.
type handOffShiftTitleDestination interface {
	Forward(ctx context.Context, rec handOffShiftTitleRecord) error
}

// handOffShiftTitleRecord is what handOffShiftTitle keeps of each CreateShift response.
type handOffShiftTitleRecord struct {
	Title   string
	ShiftID string
}

// handOffShiftTitleSupplierQuery sends records to acme.suppliers.v1.SupplierQueryService.
type handOffShiftTitleSupplierQuery struct {
	client suppliersv1.SupplierQueryServiceClient
}

func (s handOffShiftTitleSupplierQuery) Forward(ctx context.Context, rec handOffShiftTitleRecord) error {
	_, err := grpcx.Call(ctx, s.client.SuggestSuppliers, &suppliersv1.SuggestSuppliersRequest{Filter: &suppliersv1.SuggestSuppliersRequest_Filter{Query: rec.ShiftID}})
	return err
}

// handOffShiftTitleUsageRecordValidation sends records to acme.subscriptions.v1.UsageRecordValidationService.
type handOffShiftTitleUsageRecordValidation struct {
	client subscriptionsv1.UsageRecordValidationServiceClient
}

func (s handOffShiftTitleUsageRecordValidation) Forward(ctx context.Context, rec handOffShiftTitleRecord) error {
	_, err := s.client.ValidateUsageRecord(ctx, &subscriptionsv1.ValidateUsageRecordRequest{UsageRecord: &subscriptionsv1.UsageRecord{Source: rec.ShiftID}, UsageRecordId: rec.Title})
	return err
}

// handOffShiftTitleAccessPolicyValidation hands records to acme.authorization.v1.AccessPolicyValidationService.
type handOffShiftTitleAccessPolicyValidation struct {
	client authorizationv1.AccessPolicyValidationServiceClient
}

func (s handOffShiftTitleAccessPolicyValidation) Forward(ctx context.Context, rec handOffShiftTitleRecord) error {
	_, err := s.client.ValidateAccessPolicy(ctx, &authorizationv1.ValidateAccessPolicyRequest{AccessPolicy: &authorizationv1.AccessPolicy{Description: rec.Title, Name: rec.ShiftID}})
	return err
}

// handOffShiftTitleProfile passes records to acme.personalization.v1.ProfileService.
type handOffShiftTitleProfile struct {
	client personalizationv1.ProfileServiceClient
}

func (s handOffShiftTitleProfile) Forward(ctx context.Context, rec handOffShiftTitleRecord) error {
	_, err := s.client.CloneProfile(ctx, &personalizationv1.CloneProfileRequest{Profile: &personalizationv1.Profile{ProfileId: rec.ShiftID}})
	return err
}
