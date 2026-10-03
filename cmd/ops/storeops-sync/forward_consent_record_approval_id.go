package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	treasuryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/treasury/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardConsentRecordApprovalID reads acme.customers.v1.ConsentRecordApprovalService/DelegateConsentRecordApproval and hands what it keeps to the sink of its kind.
func forwardConsentRecordApprovalID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := customersv1.NewConsentRecordApprovalServiceClient(conn)
	reply, err := upstream.DelegateConsentRecordApproval(ctx, &customersv1.DelegateConsentRecordApprovalRequest{Reason: "live-forward-consent-record-approval-id"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.ConsentRecordApprovalService/DelegateConsentRecordApproval: %w", err)
	}
	entry := forwardConsentRecordApprovalIDRecord{
		CorrelationID:   reply.GetResult().GetCorrelationId(),
		Status:          reply.GetOutcome().GetStatus(),
		ConsentRecordID: reply.GetConsentRecord().GetConsentRecordId(),
		Message:         reply.GetOutcome().GetMessage(),
	}
	return deliverForwardConsentRecordApprovalID(ctx, "cash-position-calculation", entry, conn)
}

// forwardConsentRecordApprovalIDTarget is where forwardConsentRecordApprovalID hands each record.
type forwardConsentRecordApprovalIDTarget interface {
	Push(ctx context.Context, rec forwardConsentRecordApprovalIDRecord) error
}

// forwardConsentRecordApprovalIDRecord is what forwardConsentRecordApprovalID keeps of each DelegateConsentRecordApproval response.
type forwardConsentRecordApprovalIDRecord struct {
	CorrelationID   string
	Status          string
	ConsentRecordID string
	Message         string
}

// forwardConsentRecordApprovalIDSellerListingLifecycle writes records to acme.sellers.v1.SellerListingLifecycleService.
type forwardConsentRecordApprovalIDSellerListingLifecycle struct {
	client sellersv1.SellerListingLifecycleServiceClient
}

func (s forwardConsentRecordApprovalIDSellerListingLifecycle) Push(ctx context.Context, rec forwardConsentRecordApprovalIDRecord) error {
	_, err := s.client.GetSellerListingLifecycle(ctx, &sellersv1.GetSellerListingLifecycleRequest{SellerListingId: rec.Message})
	return err
}

// forwardConsentRecordApprovalIDCashPositionCalculation writes records to acme.treasury.v1.CashPositionCalculationService.
type forwardConsentRecordApprovalIDCashPositionCalculation struct {
	client treasuryv1.CashPositionCalculationServiceClient
}

func (s forwardConsentRecordApprovalIDCashPositionCalculation) Push(ctx context.Context, rec forwardConsentRecordApprovalIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetCashPositionRates, &treasuryv1.GetCashPositionRatesRequest{CashPositionId: rec.Status})
	return err
}

// forwardConsentRecordApprovalIDLogOnly only logs, for kinds no service takes yet.
type forwardConsentRecordApprovalIDLogOnly struct{}

func (forwardConsentRecordApprovalIDLogOnly) Push(ctx context.Context, rec forwardConsentRecordApprovalIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverForwardConsentRecordApprovalID hands a record to the sink of its kind.
func deliverForwardConsentRecordApprovalID(ctx context.Context, kind string, rec forwardConsentRecordApprovalIDRecord, conn grpc.ClientConnInterface) error {
	var sink forwardConsentRecordApprovalIDTarget = forwardConsentRecordApprovalIDLogOnly{}
	switch kind {
	case "seller-listing-lifecycle":
		sink = forwardConsentRecordApprovalIDSellerListingLifecycle{client: sellersv1.NewSellerListingLifecycleServiceClient(conn)}
	case "cash-position-calculation":
		sink = forwardConsentRecordApprovalIDCashPositionCalculation{client: treasuryv1.NewCashPositionCalculationServiceClient(conn)}
	}
	return sink.Push(ctx, rec)
}
