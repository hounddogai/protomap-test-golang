package main

import (
	"context"
	"fmt"

	admissionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/admissions/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayProductDecisionStatus reads acme.catalog.v1.ProductValidationService/ExplainProductDecision and hands what it keeps to the sink of its kind.
func replayProductDecisionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewProductValidationServiceClient(conn)
	got, err := reader.ExplainProductDecision(ctx, &catalogv1.ExplainProductDecisionRequest{Reason: "live-replay-product-decision-status"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductValidationService/ExplainProductDecision: %w", err)
	}
	row := replayProductDecisionStatusRecord{
		Status:    got.GetResult().GetStatus(),
		ProductID: got.GetProduct().GetProductId(),
	}
	registry := map[string]replayProductDecisionStatusTarget{}
	for _, entry := range []struct {
		kind string
		sink replayProductDecisionStatusTarget
	}{
		{"admission", replayProductDecisionStatusAdmission{client: admissionsv1.NewAdmissionServiceClient(conn)}},
		{"preference-lifecycle", replayProductDecisionStatusPreferenceLifecycle{client: customersv1.NewPreferenceLifecycleServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["preference-lifecycle"].Apply(ctx, row)
}

// replayProductDecisionStatusTarget is where replayProductDecisionStatus hands each record.
type replayProductDecisionStatusTarget interface {
	Apply(ctx context.Context, rec replayProductDecisionStatusRecord) error
}

// replayProductDecisionStatusRecord is what replayProductDecisionStatus keeps of each ExplainProductDecision response.
type replayProductDecisionStatusRecord struct {
	Status    string
	ProductID string
}

// replayProductDecisionStatusAdmission passes records to acme.admissions.v1.AdmissionService.
type replayProductDecisionStatusAdmission struct {
	client admissionsv1.AdmissionServiceClient
}

func (s replayProductDecisionStatusAdmission) Apply(ctx context.Context, rec replayProductDecisionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchAdmissions, &admissionsv1.SearchAdmissionsRequest{Filter: &admissionsv1.SearchAdmissionsRequest_Filter{Region: rec.Status}})
	return err
}

// replayProductDecisionStatusPreferenceLifecycle sends records to acme.customers.v1.PreferenceLifecycleService.
type replayProductDecisionStatusPreferenceLifecycle struct {
	client customersv1.PreferenceLifecycleServiceClient
}

func (s replayProductDecisionStatusPreferenceLifecycle) Apply(ctx context.Context, rec replayProductDecisionStatusRecord) error {
	_, err := s.client.SchedulePreferenceExpiry(ctx, &customersv1.SchedulePreferenceExpiryRequest{Preference: &customersv1.Preference{Name: rec.Status}, Reason: rec.ProductID})
	return err
}
