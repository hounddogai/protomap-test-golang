package main

import (
	"context"
	"fmt"

	anomaliesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/anomalies/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryGetAnomaliesToken reads acme.anomalies.v1.AnomalyService/BatchGetAnomalies and hands what it keeps to the sink of its kind.
func carryGetAnomaliesToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := anomaliesv1.NewAnomalyServiceClient(conn)
	got, err := origin.BatchGetAnomalies(ctx, &anomaliesv1.BatchGetAnomaliesRequest{})
	if err != nil {
		return fmt.Errorf("acme.anomalies.v1.AnomalyService/BatchGetAnomalies: %w", err)
	}
	record := carryGetAnomaliesTokenRecord{
		NextPageToken: got.GetPageInfo().GetNextPageToken(),
		Status:        got.GetResult().GetStatus(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		Message:       got.GetResult().GetMessage(),
	}
	return actOnCarryGetAnomaliesToken(ctx, "preference-lifecycle", record, conn)
}

// carryGetAnomaliesTokenSink is where carryGetAnomaliesToken hands each record.
type carryGetAnomaliesTokenSink interface {
	Apply(ctx context.Context, rec carryGetAnomaliesTokenRecord) error
}

// carryGetAnomaliesTokenRecord is what carryGetAnomaliesToken keeps of each BatchGetAnomalies response.
type carryGetAnomaliesTokenRecord struct {
	NextPageToken string
	Status        string
	CorrelationID string
	Message       string
}

// carryGetAnomaliesTokenPreferenceLifecycle sends records to acme.customers.v1.PreferenceLifecycleService.
type carryGetAnomaliesTokenPreferenceLifecycle struct {
	client customersv1.PreferenceLifecycleServiceClient
}

func (s carryGetAnomaliesTokenPreferenceLifecycle) Apply(ctx context.Context, rec carryGetAnomaliesTokenRecord) error {
	_, err := s.client.ActivatePreference(ctx, &customersv1.ActivatePreferenceRequest{PreferenceId: rec.Message})
	return err
}

// carryGetAnomaliesTokenRefundQuery hands records to acme.payments.v1.RefundQueryService.
type carryGetAnomaliesTokenRefundQuery struct {
	client paymentsv1.RefundQueryServiceClient
}

func (s carryGetAnomaliesTokenRefundQuery) Apply(ctx context.Context, rec carryGetAnomaliesTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupRefund, &paymentsv1.LookupRefundRequest{RefundId: rec.Status})
	return err
}

// actOnCarryGetAnomaliesToken runs the action registered for kind.
func actOnCarryGetAnomaliesToken(ctx context.Context, kind string, rec carryGetAnomaliesTokenRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"preference-lifecycle": func(ctx context.Context) error {
			return carryGetAnomaliesTokenPreferenceLifecycle{client: customersv1.NewPreferenceLifecycleServiceClient(conn)}.Apply(ctx, rec)
		},
		"refund-query": func(ctx context.Context) error {
			return carryGetAnomaliesTokenRefundQuery{client: paymentsv1.NewRefundQueryServiceClient(conn)}.Apply(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
