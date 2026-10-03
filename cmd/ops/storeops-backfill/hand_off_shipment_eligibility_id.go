package main

import (
	"context"
	"fmt"
	"log/slog"

	learningv1 "github.com/hounddogai/protomap-test-golang/gen/acme/learning/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffShipmentEligibilityID reads acme.shipping.v1.ShipmentValidationService/CheckShipmentEligibility and hands what it keeps to the sink of its kind.
func handOffShipmentEligibilityID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := shippingv1.NewShipmentValidationServiceClient(conn)
	found, err := reader.CheckShipmentEligibility(ctx, &shippingv1.CheckShipmentEligibilityRequest{ShipmentId: "default-hand-off-shipment-eligibility-id"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ShipmentValidationService/CheckShipmentEligibility: %w", err)
	}
	row := handOffShipmentEligibilityIDRecord{
		ShipmentID:    found.GetShipment().GetShipmentId(),
		Status:        found.GetResult().GetStatus(),
		OutcomeStatus: found.GetOutcome().GetStatus(),
	}
	return deliverHandOffShipmentEligibilityID(ctx, "loan-application", row, conn)
}

// handOffShipmentEligibilityIDSink is where handOffShipmentEligibilityID hands each record.
type handOffShipmentEligibilityIDSink interface {
	Forward(ctx context.Context, rec handOffShipmentEligibilityIDRecord) error
}

// handOffShipmentEligibilityIDRecord is what handOffShipmentEligibilityID keeps of each CheckShipmentEligibility response.
type handOffShipmentEligibilityIDRecord struct {
	ShipmentID    string
	Status        string
	OutcomeStatus string
}

// handOffShipmentEligibilityIDLoanApplication hands records to acme.lending.v1.LoanApplicationService.
type handOffShipmentEligibilityIDLoanApplication struct {
	client lendingv1.LoanApplicationServiceClient
}

func (s handOffShipmentEligibilityIDLoanApplication) Forward(ctx context.Context, rec handOffShipmentEligibilityIDRecord) error {
	_, err := s.client.GetLoanApplication(ctx, &lendingv1.GetLoanApplicationRequest{LoanApplicationId: rec.Status})
	return err
}

// handOffShipmentEligibilityIDCourseQuery writes records to acme.learning.v1.CourseQueryService.
type handOffShipmentEligibilityIDCourseQuery struct {
	client learningv1.CourseQueryServiceClient
}

func (s handOffShipmentEligibilityIDCourseQuery) Forward(ctx context.Context, rec handOffShipmentEligibilityIDRecord) error {
	_, err := s.client.SummarizeCourses(ctx, &learningv1.SummarizeCoursesRequest{CourseId: rec.OutcomeStatus, Details: &learningv1.SummarizeCoursesRequest_Details{Format: rec.Status, Cron: rec.ShipmentID}})
	return err
}

// handOffShipmentEligibilityIDSellerCalculation passes records to acme.sellers.v1.SellerCalculationService.
type handOffShipmentEligibilityIDSellerCalculation struct {
	client sellersv1.SellerCalculationServiceClient
}

func (s handOffShipmentEligibilityIDSellerCalculation) Forward(ctx context.Context, rec handOffShipmentEligibilityIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateSeller, &sellersv1.CalculateSellerRequest{SellerId: rec.Status})
	return err
}

// handOffShipmentEligibilityIDLogOnly only logs, for kinds no service takes yet.
type handOffShipmentEligibilityIDLogOnly struct{}

func (handOffShipmentEligibilityIDLogOnly) Forward(ctx context.Context, rec handOffShipmentEligibilityIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "shipmentid", rec.ShipmentID)
	return nil
}

// deliverHandOffShipmentEligibilityID hands a record to the sink of its kind.
func deliverHandOffShipmentEligibilityID(ctx context.Context, kind string, rec handOffShipmentEligibilityIDRecord, conn grpc.ClientConnInterface) error {
	var sink handOffShipmentEligibilityIDSink = handOffShipmentEligibilityIDLogOnly{}
	switch kind {
	case "loan-application":
		sink = handOffShipmentEligibilityIDLoanApplication{client: lendingv1.NewLoanApplicationServiceClient(conn)}
	case "course-query":
		sink = handOffShipmentEligibilityIDCourseQuery{client: learningv1.NewCourseQueryServiceClient(conn)}
	case "seller-calculation":
		sink = handOffShipmentEligibilityIDSellerCalculation{client: sellersv1.NewSellerCalculationServiceClient(conn)}
	}
	return sink.Forward(ctx, rec)
}
