package main

import (
	"context"
	"fmt"
	"log/slog"

	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	patientappv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patientapp/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// exportParcelName reads acme.shipping.v1.ParcelValidationService/PreviewParcel and hands what it keeps to the sink of its kind.
func exportParcelName(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := shippingv1.NewParcelValidationServiceClient(conn)
	reply, err := upstream.PreviewParcel(ctx, &shippingv1.PreviewParcelRequest{ParcelId: "current-export-parcel-name"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ParcelValidationService/PreviewParcel: %w", err)
	}
	rec := exportParcelNameRecord{
		Name:        reply.GetParcel().GetName(),
		Code:        reply.GetParcel().GetCode(),
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		ParcelID:    reply.GetParcel().GetParcelId(),
	}
	return deliverExportParcelName(ctx, "merchandising-rule-approval", rec, conn)
}

// exportParcelNameDestination is where exportParcelName hands each record.
type exportParcelNameDestination interface {
	Apply(ctx context.Context, rec exportParcelNameRecord) error
}

// exportParcelNameRecord is what exportParcelName keeps of each PreviewParcel response.
type exportParcelNameRecord struct {
	Name        string
	Code        string
	ReferenceID string
	ParcelID    string
}

// exportParcelNamePatientHome passes records to acme.patientapp.v1.PatientHomeService.
type exportParcelNamePatientHome struct {
	client patientappv1.PatientHomeServiceClient
}

func (s exportParcelNamePatientHome) Apply(ctx context.Context, rec exportParcelNameRecord) error {
	_, err := s.client.SearchPatientHomes(ctx, &patientappv1.SearchPatientHomesRequest{Filter: &patientappv1.SearchPatientHomesRequest_Filter{Region: rec.ReferenceID, Query: rec.ParcelID}})
	return err
}

// exportParcelNameStockReservationWorkflow sends records to acme.inventory.v1.StockReservationWorkflowService.
type exportParcelNameStockReservationWorkflow struct {
	client inventoryv1.StockReservationWorkflowServiceClient
}

func (s exportParcelNameStockReservationWorkflow) Apply(ctx context.Context, rec exportParcelNameRecord) error {
	_, err := s.client.CancelStockReservationWorkflow(ctx, &inventoryv1.CancelStockReservationWorkflowRequest{StockReservation: &inventoryv1.StockReservation{StockReservationId: rec.ParcelID}, Reason: rec.ReferenceID, Details: &inventoryv1.CancelStockReservationWorkflowRequest_Details{Step: rec.Name}})
	return err
}

// exportParcelNameMerchandisingRuleApproval passes records to acme.merchandising.v1.MerchandisingRuleApprovalService.
type exportParcelNameMerchandisingRuleApproval struct {
	client merchandisingv1.MerchandisingRuleApprovalServiceClient
}

func (s exportParcelNameMerchandisingRuleApproval) Apply(ctx context.Context, rec exportParcelNameRecord) error {
	_, err := s.client.ListPendingMerchandisingRules(ctx, &merchandisingv1.ListPendingMerchandisingRulesRequest{Filter: &merchandisingv1.ListPendingMerchandisingRulesRequest_Filter{OwnerId: rec.ParcelID, Region: rec.Code}, OrderBy: rec.Name})
	return err
}

// exportParcelNameLogOnly only logs, for kinds no service takes yet.
type exportParcelNameLogOnly struct{}

func (exportParcelNameLogOnly) Apply(ctx context.Context, rec exportParcelNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// deliverExportParcelName hands a record to the sink of its kind.
func deliverExportParcelName(ctx context.Context, kind string, rec exportParcelNameRecord, conn grpc.ClientConnInterface) error {
	var sink exportParcelNameDestination = exportParcelNameLogOnly{}
	switch kind {
	case "patient-home":
		sink = exportParcelNamePatientHome{client: patientappv1.NewPatientHomeServiceClient(conn)}
	case "stock-reservation-workflow":
		sink = exportParcelNameStockReservationWorkflow{client: inventoryv1.NewStockReservationWorkflowServiceClient(conn)}
	case "merchandising-rule-approval":
		sink = exportParcelNameMerchandisingRuleApproval{client: merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
