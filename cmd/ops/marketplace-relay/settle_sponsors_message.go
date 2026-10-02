package main

import (
	"context"
	"fmt"
	"log/slog"

	admissionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/admissions/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	procurementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/procurement/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	sponsorshipsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sponsorships/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleSponsorsMessage reads acme.sponsorships.v1.SponsorQueryService/FindSponsors and hands what it keeps to the sink of its kind.
func settleSponsorsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := sponsorshipsv1.NewSponsorQueryServiceClient(conn)
	found, err := reader.FindSponsors(ctx, &sponsorshipsv1.FindSponsorsRequest{OrderBy: "main-settle-sponsors-message"})
	if err != nil {
		return fmt.Errorf("acme.sponsorships.v1.SponsorQueryService/FindSponsors: %w", err)
	}
	entry := settleSponsorsMessageRecord{
		Message: found.GetResult().GetMessage(),
		Status:  found.GetResult().GetStatus(),
	}
	return deliverSettleSponsorsMessage(ctx, "purchase-requisition-calculation", entry, conn)
}

// settleSponsorsMessageSink is where settleSponsorsMessage hands each record.
type settleSponsorsMessageSink interface {
	Apply(ctx context.Context, rec settleSponsorsMessageRecord) error
}

// settleSponsorsMessageRecord is what settleSponsorsMessage keeps of each FindSponsors response.
type settleSponsorsMessageRecord struct {
	Message string
	Status  string
}

// settleSponsorsMessageSellerScorecardCalculation hands records to acme.sellers.v1.SellerScorecardCalculationService.
type settleSponsorsMessageSellerScorecardCalculation struct {
	client sellersv1.SellerScorecardCalculationServiceClient
}

func (s settleSponsorsMessageSellerScorecardCalculation) Apply(ctx context.Context, rec settleSponsorsMessageRecord) error {
	_, err := s.client.CompareSellerScorecardOptions(ctx, &sellersv1.CompareSellerScorecardOptionsRequest{SellerScorecard: &sellersv1.SellerScorecard{SellerScorecardId: rec.Message, Number: rec.Status}})
	return err
}

// settleSponsorsMessageAdmissionCalculation passes records to acme.admissions.v1.AdmissionCalculationService.
type settleSponsorsMessageAdmissionCalculation struct {
	client admissionsv1.AdmissionCalculationServiceClient
}

func (s settleSponsorsMessageAdmissionCalculation) Apply(ctx context.Context, rec settleSponsorsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateAdmissions, &admissionsv1.RecalculateAdmissionsRequest{Admission: &admissionsv1.Admission{AdmissionId: rec.Status}, Details: &admissionsv1.RecalculateAdmissionsRequest_Details{CurrencyCode: rec.Message}})
	return err
}

// settleSponsorsMessagePreferenceCalculation hands records to acme.customers.v1.PreferenceCalculationService.
type settleSponsorsMessagePreferenceCalculation struct {
	client customersv1.PreferenceCalculationServiceClient
}

func (s settleSponsorsMessagePreferenceCalculation) Apply(ctx context.Context, rec settleSponsorsMessageRecord) error {
	_, err := s.client.EstimatePreference(ctx, &customersv1.EstimatePreferenceRequest{Preference: &customersv1.Preference{PreferenceId: rec.Status}, Reason: rec.Message})
	return err
}

// settleSponsorsMessagePurchaseRequisitionCalculation sends records to acme.procurement.v1.PurchaseRequisitionCalculationService.
type settleSponsorsMessagePurchaseRequisitionCalculation struct {
	client procurementv1.PurchaseRequisitionCalculationServiceClient
}

func (s settleSponsorsMessagePurchaseRequisitionCalculation) Apply(ctx context.Context, rec settleSponsorsMessageRecord) error {
	_, err := s.client.RecalculatePurchaseRequisitions(ctx, &procurementv1.RecalculatePurchaseRequisitionsRequest{PurchaseRequisition: &procurementv1.PurchaseRequisition{Notes: rec.Message}})
	return err
}

// settleSponsorsMessageLogOnly only logs, for kinds no service takes yet.
type settleSponsorsMessageLogOnly struct{}

func (settleSponsorsMessageLogOnly) Apply(ctx context.Context, rec settleSponsorsMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// deliverSettleSponsorsMessage hands a record to the sink of its kind.
func deliverSettleSponsorsMessage(ctx context.Context, kind string, rec settleSponsorsMessageRecord, conn grpc.ClientConnInterface) error {
	var sink settleSponsorsMessageSink = settleSponsorsMessageLogOnly{}
	switch kind {
	case "seller-scorecard-calculation":
		sink = settleSponsorsMessageSellerScorecardCalculation{client: sellersv1.NewSellerScorecardCalculationServiceClient(conn)}
	case "admission-calculation":
		sink = settleSponsorsMessageAdmissionCalculation{client: admissionsv1.NewAdmissionCalculationServiceClient(conn)}
	case "preference-calculation":
		sink = settleSponsorsMessagePreferenceCalculation{client: customersv1.NewPreferenceCalculationServiceClient(conn)}
	case "purchase-requisition-calculation":
		sink = settleSponsorsMessagePurchaseRequisitionCalculation{client: procurementv1.NewPurchaseRequisitionCalculationServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
