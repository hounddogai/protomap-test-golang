package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncSearchQueryKind reads acme.search.v1.SearchQueryAdminService/UnlockSearchQuery and hands what it keeps to the sink of its kind.
func syncSearchQueryKind(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := searchv1.NewSearchQueryAdminServiceClient(conn)
	got, err := upstream.UnlockSearchQuery(ctx, &searchv1.UnlockSearchQueryRequest{Reason: "nightly-sync-search-query-kind"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchQueryAdminService/UnlockSearchQuery: %w", err)
	}
	rec := syncSearchQueryKindRecord{
		Kind:          got.GetSearchQuery().GetKind(),
		CorrelationID: got.GetSearchQuery().GetCorrelationId(),
	}
	sinks := map[string]syncSearchQueryKindWriter{
		"fraud-signal-validation": syncSearchQueryKindFraudSignalValidation{client: fraudv1.NewFraudSignalValidationServiceClient(conn)},
		"parcel-validation":       syncSearchQueryKindParcelValidation{client: shippingv1.NewParcelValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "parcel-validation" {
			continue
		}
		if err := sink.Send(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// syncSearchQueryKindWriter is where syncSearchQueryKind hands each record.
type syncSearchQueryKindWriter interface {
	Send(ctx context.Context, rec syncSearchQueryKindRecord) error
}

// syncSearchQueryKindRecord is what syncSearchQueryKind keeps of each UnlockSearchQuery response.
type syncSearchQueryKindRecord struct {
	Kind          string
	CorrelationID string
}

// syncSearchQueryKindFraudSignalValidation writes records to acme.fraud.v1.FraudSignalValidationService.
type syncSearchQueryKindFraudSignalValidation struct {
	client fraudv1.FraudSignalValidationServiceClient
}

func (s syncSearchQueryKindFraudSignalValidation) Send(ctx context.Context, rec syncSearchQueryKindRecord) error {
	_, err := grpcx.Call(ctx, s.client.NormalizeFraudSignal, &fraudv1.NormalizeFraudSignalRequest{FraudSignal: &fraudv1.FraudSignal{CorrelationId: rec.CorrelationID}})
	return err
}

// syncSearchQueryKindParcelValidation sends records to acme.shipping.v1.ParcelValidationService.
type syncSearchQueryKindParcelValidation struct {
	client shippingv1.ParcelValidationServiceClient
}

func (s syncSearchQueryKindParcelValidation) Send(ctx context.Context, rec syncSearchQueryKindRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetParcelRules, &shippingv1.GetParcelRulesRequest{ParcelId: rec.CorrelationID})
	return err
}
