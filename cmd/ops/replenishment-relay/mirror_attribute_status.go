package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// mirrorAttributeStatus reads acme.catalog.v1.AttributeValidationService/ValidateAttribute and hands what it keeps to the sink of its kind.
func mirrorAttributeStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := catalogv1.NewAttributeValidationServiceClient(conn)
	got, err := upstream.ValidateAttribute(ctx, &catalogv1.ValidateAttributeRequest{AttributeId: "live-mirror-attribute-status"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.AttributeValidationService/ValidateAttribute: %w", err)
	}
	record := mirrorAttributeStatusRecord{
		Status:        text.Normalize(got.GetResult().GetStatus()),
		AttributeID:   got.GetAttribute().GetAttributeId(),
		ReferenceID:   got.GetOutcome().GetReferenceId(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	sinks := []mirrorAttributeStatusDestination{
		mirrorAttributeStatusCollectionApproval{client: merchandisingv1.NewCollectionApprovalServiceClient(conn)},
		mirrorAttributeStatusCarrierRateLifecycle{client: shippingv1.NewCarrierRateLifecycleServiceClient(conn)},
		mirrorAttributeStatusNotificationValidation{client: notificationsv1.NewNotificationValidationServiceClient(conn)},
	}
	return sinks[0].Send(ctx, record)
}

// mirrorAttributeStatusDestination is where mirrorAttributeStatus hands each record.
type mirrorAttributeStatusDestination interface {
	Send(ctx context.Context, rec mirrorAttributeStatusRecord) error
}

// mirrorAttributeStatusRecord is what mirrorAttributeStatus keeps of each ValidateAttribute response.
type mirrorAttributeStatusRecord struct {
	Status        string
	AttributeID   string
	ReferenceID   string
	CorrelationID string
}

// mirrorAttributeStatusCollectionApproval hands records to acme.merchandising.v1.CollectionApprovalService.
type mirrorAttributeStatusCollectionApproval struct {
	client merchandisingv1.CollectionApprovalServiceClient
}

func (s mirrorAttributeStatusCollectionApproval) Send(ctx context.Context, rec mirrorAttributeStatusRecord) error {
	_, err := s.client.SubmitCollection(ctx, &merchandisingv1.SubmitCollectionRequest{Details: &merchandisingv1.SubmitCollectionRequest_Details{ApproverEmail: rec.ReferenceID}, Collection: &merchandisingv1.Collection{Name: rec.AttributeID}})
	return err
}

// mirrorAttributeStatusCarrierRateLifecycle sends records to acme.shipping.v1.CarrierRateLifecycleService.
type mirrorAttributeStatusCarrierRateLifecycle struct {
	client shippingv1.CarrierRateLifecycleServiceClient
}

func (s mirrorAttributeStatusCarrierRateLifecycle) Send(ctx context.Context, rec mirrorAttributeStatusRecord) error {
	_, err := s.client.TerminateCarrierRate(ctx, &shippingv1.TerminateCarrierRateRequest{Details: &shippingv1.TerminateCarrierRateRequest_Details{ReasonCode: rec.ReferenceID}, Reason: rec.AttributeID})
	return err
}

// mirrorAttributeStatusNotificationValidation passes records to acme.notifications.v1.NotificationValidationService.
type mirrorAttributeStatusNotificationValidation struct {
	client notificationsv1.NotificationValidationServiceClient
}

func (s mirrorAttributeStatusNotificationValidation) Send(ctx context.Context, rec mirrorAttributeStatusRecord) error {
	_, err := s.client.ValidateNotification(ctx, &notificationsv1.ValidateNotificationRequest{Details: &notificationsv1.ValidateNotificationRequest_Details{Locale: rec.AttributeID}})
	return err
}
