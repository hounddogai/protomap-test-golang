package main

import (
	"context"
	"fmt"

	admissionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/admissions/v1"
	anomaliesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/anomalies/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateSearchQueryID reads acme.search.v1.SearchQueryAdminService/RepairSearchQuery and hands what it keeps to the sink of its kind.
func propagateSearchQueryID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := searchv1.NewSearchQueryAdminServiceClient(conn)
	found, err := source.RepairSearchQuery(ctx, &searchv1.RepairSearchQueryRequest{Reason: "primary-propagate-search-query-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SearchQueryAdminService/RepairSearchQuery: %w", err)
	}
	record := propagateSearchQueryIDRecord{
		ReferenceID: found.GetOutcome().GetReferenceId(),
		Status:      found.GetResult().GetStatus(),
	}
	sinks := map[string]propagateSearchQueryIDSink{
		"carrier-rate-approval":           propagateSearchQueryIDCarrierRateApproval{client: shippingv1.NewCarrierRateApprovalServiceClient(conn)},
		"anomaly":                         propagateSearchQueryIDAnomaly{client: anomaliesv1.NewAnomalyServiceClient(conn)},
		"admission-calculation":           propagateSearchQueryIDAdmissionCalculation{client: admissionsv1.NewAdmissionCalculationServiceClient(conn)},
		"gift-card-transaction-lifecycle": propagateSearchQueryIDGiftCardTransactionLifecycle{client: giftcardsv1.NewGiftCardTransactionLifecycleServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "gift-card-transaction-lifecycle" {
			continue
		}
		if err := sink.Push(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// propagateSearchQueryIDSink is where propagateSearchQueryID hands each record.
type propagateSearchQueryIDSink interface {
	Push(ctx context.Context, rec propagateSearchQueryIDRecord) error
}

// propagateSearchQueryIDRecord is what propagateSearchQueryID keeps of each RepairSearchQuery response.
type propagateSearchQueryIDRecord struct {
	ReferenceID string
	Status      string
}

// propagateSearchQueryIDCarrierRateApproval passes records to acme.shipping.v1.CarrierRateApprovalService.
type propagateSearchQueryIDCarrierRateApproval struct {
	client shippingv1.CarrierRateApprovalServiceClient
}

func (s propagateSearchQueryIDCarrierRateApproval) Push(ctx context.Context, rec propagateSearchQueryIDRecord) error {
	_, err := s.client.EscalateCarrierRate(ctx, &shippingv1.EscalateCarrierRateRequest{Details: &shippingv1.EscalateCarrierRateRequest_Details{ApproverEmail: rec.Status}, CarrierRate: &shippingv1.CarrierRate{CarrierRateId: rec.ReferenceID}})
	return err
}

// propagateSearchQueryIDAnomaly passes records to acme.anomalies.v1.AnomalyService.
type propagateSearchQueryIDAnomaly struct {
	client anomaliesv1.AnomalyServiceClient
}

func (s propagateSearchQueryIDAnomaly) Push(ctx context.Context, rec propagateSearchQueryIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateAnomaly, &anomaliesv1.CreateAnomalyRequest{Anomaly: &anomaliesv1.Anomaly{AnomalyId: rec.Status}})
	return err
}

// propagateSearchQueryIDAdmissionCalculation sends records to acme.admissions.v1.AdmissionCalculationService.
type propagateSearchQueryIDAdmissionCalculation struct {
	client admissionsv1.AdmissionCalculationServiceClient
}

func (s propagateSearchQueryIDAdmissionCalculation) Push(ctx context.Context, rec propagateSearchQueryIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainAdmissionCalculation, &admissionsv1.ExplainAdmissionCalculationRequest{Admission: &admissionsv1.Admission{Kind: rec.ReferenceID}})
	return err
}

// propagateSearchQueryIDGiftCardTransactionLifecycle passes records to acme.giftcards.v1.GiftCardTransactionLifecycleService.
type propagateSearchQueryIDGiftCardTransactionLifecycle struct {
	client giftcardsv1.GiftCardTransactionLifecycleServiceClient
}

func (s propagateSearchQueryIDGiftCardTransactionLifecycle) Push(ctx context.Context, rec propagateSearchQueryIDRecord) error {
	_, err := s.client.RenewGiftCardTransaction(ctx, &giftcardsv1.RenewGiftCardTransactionRequest{Details: &giftcardsv1.RenewGiftCardTransactionRequest_Details{ReasonCode: rec.Status}, Reason: rec.ReferenceID})
	return err
}
