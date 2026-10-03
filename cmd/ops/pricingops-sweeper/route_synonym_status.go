package main

import (
	"context"
	"fmt"
	"log/slog"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeSynonymStatus reads acme.search.v1.SynonymAdminService/RestoreSynonym and hands what it keeps to the sink of its kind.
func routeSynonymStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := searchv1.NewSynonymAdminServiceClient(conn)
	resp, err := reader.RestoreSynonym(ctx, &searchv1.RestoreSynonymRequest{Reason: "default-route-synonym-status"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SynonymAdminService/RestoreSynonym: %w", err)
	}
	entry := routeSynonymStatusRecord{
		Status:      resp.GetResult().GetStatus(),
		Description: resp.GetSynonym().GetDescription(),
	}
	return deliverRouteSynonymStatus(ctx, "fixed-asset", entry, conn)
}

// routeSynonymStatusTarget is where routeSynonymStatus hands each record.
type routeSynonymStatusTarget interface {
	Apply(ctx context.Context, rec routeSynonymStatusRecord) error
}

// routeSynonymStatusRecord is what routeSynonymStatus keeps of each RestoreSynonym response.
type routeSynonymStatusRecord struct {
	Status      string
	Description string
}

// routeSynonymStatusFixedAsset sends records to acme.assets.v1.FixedAssetService.
type routeSynonymStatusFixedAsset struct {
	client assetsv1.FixedAssetServiceClient
}

func (s routeSynonymStatusFixedAsset) Apply(ctx context.Context, rec routeSynonymStatusRecord) error {
	_, err := s.client.DeleteFixedAsset(ctx, &assetsv1.DeleteFixedAssetRequest{Reason: rec.Description})
	return err
}

// routeSynonymStatusCurrencyRateValidation hands records to acme.pricing.v1.CurrencyRateValidationService.
type routeSynonymStatusCurrencyRateValidation struct {
	client pricingv1.CurrencyRateValidationServiceClient
}

func (s routeSynonymStatusCurrencyRateValidation) Apply(ctx context.Context, rec routeSynonymStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.NormalizeCurrencyRate, &pricingv1.NormalizeCurrencyRateRequest{Details: &pricingv1.NormalizeCurrencyRateRequest_Details{Locale: rec.Description}})
	return err
}

// routeSynonymStatusLogOnly only logs, for kinds no service takes yet.
type routeSynonymStatusLogOnly struct{}

func (routeSynonymStatusLogOnly) Apply(ctx context.Context, rec routeSynonymStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverRouteSynonymStatus hands a record to the sink of its kind.
func deliverRouteSynonymStatus(ctx context.Context, kind string, rec routeSynonymStatusRecord, conn grpc.ClientConnInterface) error {
	var sink routeSynonymStatusTarget = routeSynonymStatusLogOnly{}
	switch kind {
	case "fixed-asset":
		sink = routeSynonymStatusFixedAsset{client: assetsv1.NewFixedAssetServiceClient(conn)}
	case "currency-rate-validation":
		sink = routeSynonymStatusCurrencyRateValidation{client: pricingv1.NewCurrencyRateValidationServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
