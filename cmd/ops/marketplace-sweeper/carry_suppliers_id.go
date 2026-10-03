package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	sponsorshipsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sponsorships/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carrySuppliersID reads acme.suppliers.v1.SupplierQueryService/FindSuppliers and hands what it keeps to the sink of its kind.
func carrySuppliersID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := suppliersv1.NewSupplierQueryServiceClient(conn)
	got, err := reader.FindSuppliers(ctx, &suppliersv1.FindSuppliersRequest{OrderBy: "default-carry-suppliers-id"})
	if err != nil {
		return fmt.Errorf("acme.suppliers.v1.SupplierQueryService/FindSuppliers: %w", err)
	}
	row := carrySuppliersIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		NextPageToken: text.Normalize(got.GetPageInfo().GetNextPageToken()),
	}
	registry := map[string]carrySuppliersIDTarget{}
	for _, entry := range []struct {
		kind string
		sink carrySuppliersIDTarget
	}{
		{"cart-rule-calculation", carrySuppliersIDCartRuleCalculation{client: cartv1.NewCartRuleCalculationServiceClient(conn)}},
		{"sponsor", carrySuppliersIDSponsor{client: sponsorshipsv1.NewSponsorServiceClient(conn)}},
		{"job-opening-query", carrySuppliersIDJobOpeningQuery{client: recruitingv1.NewJobOpeningQueryServiceClient(conn)}},
		{"currency-rate-approval", carrySuppliersIDCurrencyRateApproval{client: pricingv1.NewCurrencyRateApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["sponsor"].Send(ctx, row)
}

// carrySuppliersIDTarget is where carrySuppliersID hands each record.
type carrySuppliersIDTarget interface {
	Send(ctx context.Context, rec carrySuppliersIDRecord) error
}

// carrySuppliersIDRecord is what carrySuppliersID keeps of each FindSuppliers response.
type carrySuppliersIDRecord struct {
	CorrelationID string
	Message       string
	NextPageToken string
}

// carrySuppliersIDCartRuleCalculation writes records to acme.cart.v1.CartRuleCalculationService.
type carrySuppliersIDCartRuleCalculation struct {
	client cartv1.CartRuleCalculationServiceClient
}

func (s carrySuppliersIDCartRuleCalculation) Send(ctx context.Context, rec carrySuppliersIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SimulateCartRule, &cartv1.SimulateCartRuleRequest{CartRule: &cartv1.CartRule{Name: rec.CorrelationID, CartRuleId: rec.Message}, Reason: rec.NextPageToken})
	return err
}

// carrySuppliersIDSponsor hands records to acme.sponsorships.v1.SponsorService.
type carrySuppliersIDSponsor struct {
	client sponsorshipsv1.SponsorServiceClient
}

func (s carrySuppliersIDSponsor) Send(ctx context.Context, rec carrySuppliersIDRecord) error {
	_, err := s.client.UpdateSponsor(ctx, &sponsorshipsv1.UpdateSponsorRequest{Sponsor: &sponsorshipsv1.Sponsor{SponsorId: rec.Message}})
	return err
}

// carrySuppliersIDJobOpeningQuery hands records to acme.recruiting.v1.JobOpeningQueryService.
type carrySuppliersIDJobOpeningQuery struct {
	client recruitingv1.JobOpeningQueryServiceClient
}

func (s carrySuppliersIDJobOpeningQuery) Send(ctx context.Context, rec carrySuppliersIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CountJobOpenings, &recruitingv1.CountJobOpeningsRequest{Filter: &recruitingv1.CountJobOpeningsRequest_Filter{OwnerId: rec.CorrelationID}, OrderBy: rec.NextPageToken})
	return err
}

// carrySuppliersIDCurrencyRateApproval passes records to acme.pricing.v1.CurrencyRateApprovalService.
type carrySuppliersIDCurrencyRateApproval struct {
	client pricingv1.CurrencyRateApprovalServiceClient
}

func (s carrySuppliersIDCurrencyRateApproval) Send(ctx context.Context, rec carrySuppliersIDRecord) error {
	_, err := s.client.GetCurrencyRateApprovalStatus(ctx, &pricingv1.GetCurrencyRateApprovalStatusRequest{CurrencyRateId: rec.CorrelationID})
	return err
}
