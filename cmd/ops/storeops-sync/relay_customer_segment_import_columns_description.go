package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	travelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/travel/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// relayCustomerSegmentImportColumnsDescription reads acme.customers.v1.CustomerSegmentImportService/MapCustomerSegmentImportColumns and hands what it keeps to the sink of its kind.
func relayCustomerSegmentImportColumnsDescription(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := customersv1.NewCustomerSegmentImportServiceClient(conn)
	found, err := origin.MapCustomerSegmentImportColumns(ctx, &customersv1.MapCustomerSegmentImportColumnsRequest{CustomerSegmentId: "primary-relay-customer-segment-import-columns-description"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.CustomerSegmentImportService/MapCustomerSegmentImportColumns: %w", err)
	}
	row := relayCustomerSegmentImportColumnsDescriptionRecord{
		Description:   found.GetCustomerSegment().GetDescription(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		Name:          text.Normalize(found.GetCustomerSegment().GetName()),
		Message:       found.GetOutcome().GetMessage(),
	}
	return actOnRelayCustomerSegmentImportColumnsDescription(ctx, "customer-approval", row, conn)
}

// relayCustomerSegmentImportColumnsDescriptionWriter is where relayCustomerSegmentImportColumnsDescription hands each record.
type relayCustomerSegmentImportColumnsDescriptionWriter interface {
	Forward(ctx context.Context, rec relayCustomerSegmentImportColumnsDescriptionRecord) error
}

// relayCustomerSegmentImportColumnsDescriptionRecord is what relayCustomerSegmentImportColumnsDescription keeps of each MapCustomerSegmentImportColumns response.
type relayCustomerSegmentImportColumnsDescriptionRecord struct {
	Description   string
	CorrelationID string
	Name          string
	Message       string
}

// relayCustomerSegmentImportColumnsDescriptionPayment sends records to acme.payments.v1.PaymentService.
type relayCustomerSegmentImportColumnsDescriptionPayment struct {
	client paymentsv1.PaymentServiceClient
}

func (s relayCustomerSegmentImportColumnsDescriptionPayment) Forward(ctx context.Context, rec relayCustomerSegmentImportColumnsDescriptionRecord) error {
	_, err := s.client.DeletePayment(ctx, &paymentsv1.DeletePaymentRequest{PaymentId: rec.CorrelationID, Etag: rec.Message})
	return err
}

// relayCustomerSegmentImportColumnsDescriptionCustomerApproval passes records to acme.customers.v1.CustomerApprovalService.
type relayCustomerSegmentImportColumnsDescriptionCustomerApproval struct {
	client customersv1.CustomerApprovalServiceClient
}

func (s relayCustomerSegmentImportColumnsDescriptionCustomerApproval) Forward(ctx context.Context, rec relayCustomerSegmentImportColumnsDescriptionRecord) error {
	_, err := s.client.RejectCustomer(ctx, &customersv1.RejectCustomerRequest{Details: &customersv1.RejectCustomerRequest_Details{Comment: rec.Message}})
	return err
}

// relayCustomerSegmentImportColumnsDescriptionTripQuery writes records to acme.travel.v1.TripQueryService.
type relayCustomerSegmentImportColumnsDescriptionTripQuery struct {
	client travelv1.TripQueryServiceClient
}

func (s relayCustomerSegmentImportColumnsDescriptionTripQuery) Forward(ctx context.Context, rec relayCustomerSegmentImportColumnsDescriptionRecord) error {
	_, err := s.client.SuggestTrips(ctx, &travelv1.SuggestTripsRequest{Filter: &travelv1.SuggestTripsRequest_Filter{Query: rec.Name}})
	return err
}

// actOnRelayCustomerSegmentImportColumnsDescription runs the action registered for kind.
func actOnRelayCustomerSegmentImportColumnsDescription(ctx context.Context, kind string, rec relayCustomerSegmentImportColumnsDescriptionRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"payment": func(ctx context.Context) error {
			return relayCustomerSegmentImportColumnsDescriptionPayment{client: paymentsv1.NewPaymentServiceClient(conn)}.Forward(ctx, rec)
		},
		"customer-approval": func(ctx context.Context) error {
			return relayCustomerSegmentImportColumnsDescriptionCustomerApproval{client: customersv1.NewCustomerApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"trip-query": func(ctx context.Context) error {
			return relayCustomerSegmentImportColumnsDescriptionTripQuery{client: travelv1.NewTripQueryServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
