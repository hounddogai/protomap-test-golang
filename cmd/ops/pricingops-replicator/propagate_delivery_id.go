package main

import (
	"context"
	"fmt"

	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	featurestorev1 "github.com/hounddogai/protomap-test-golang/gen/acme/featurestore/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	telehealthv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telehealth/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateDeliveryID reads acme.deliveries.v1.DeliveryService/UpdateDelivery and hands what it keeps to the sink of its kind.
func propagateDeliveryID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := deliveriesv1.NewDeliveryServiceClient(conn)
	reply, err := source.UpdateDelivery(ctx, &deliveriesv1.UpdateDeliveryRequest{})
	if err != nil {
		return fmt.Errorf("acme.deliveries.v1.DeliveryService/UpdateDelivery: %w", err)
	}
	record := propagateDeliveryIDRecord{
		DeliveryID: reply.GetDelivery().GetDeliveryId(),
		Number:     reply.GetDelivery().GetNumber(),
	}
	sinks := map[string]propagateDeliveryIDTarget{
		"payment-calculation":      propagateDeliveryIDPaymentCalculation{client: paymentsv1.NewPaymentCalculationServiceClient(conn)},
		"feature-view-calculation": propagateDeliveryIDFeatureViewCalculation{client: featurestorev1.NewFeatureViewCalculationServiceClient(conn)},
		"video-visit":              propagateDeliveryIDVideoVisit{client: telehealthv1.NewVideoVisitServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "payment-calculation" {
			continue
		}
		if err := sink.Apply(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// propagateDeliveryIDTarget is where propagateDeliveryID hands each record.
type propagateDeliveryIDTarget interface {
	Apply(ctx context.Context, rec propagateDeliveryIDRecord) error
}

// propagateDeliveryIDRecord is what propagateDeliveryID keeps of each UpdateDelivery response.
type propagateDeliveryIDRecord struct {
	DeliveryID string
	Number     string
}

// propagateDeliveryIDPaymentCalculation passes records to acme.payments.v1.PaymentCalculationService.
type propagateDeliveryIDPaymentCalculation struct {
	client paymentsv1.PaymentCalculationServiceClient
}

func (s propagateDeliveryIDPaymentCalculation) Apply(ctx context.Context, rec propagateDeliveryIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculatePayments, &paymentsv1.RecalculatePaymentsRequest{Payment: &paymentsv1.Payment{Notes: rec.Number}})
	return err
}

// propagateDeliveryIDFeatureViewCalculation hands records to acme.featurestore.v1.FeatureViewCalculationService.
type propagateDeliveryIDFeatureViewCalculation struct {
	client featurestorev1.FeatureViewCalculationServiceClient
}

func (s propagateDeliveryIDFeatureViewCalculation) Apply(ctx context.Context, rec propagateDeliveryIDRecord) error {
	_, err := s.client.EstimateFeatureView(ctx, &featurestorev1.EstimateFeatureViewRequest{Reason: rec.Number})
	return err
}

// propagateDeliveryIDVideoVisit writes records to acme.telehealth.v1.VideoVisitService.
type propagateDeliveryIDVideoVisit struct {
	client telehealthv1.VideoVisitServiceClient
}

func (s propagateDeliveryIDVideoVisit) Apply(ctx context.Context, rec propagateDeliveryIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CloneVideoVisit, &telehealthv1.CloneVideoVisitRequest{VideoVisit: &telehealthv1.VideoVisit{VideoVisitId: rec.DeliveryID}})
	return err
}
