package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	employeeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employeeportal/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// pushSecretStatus reads acme.secrets.v1.SecretService/CloneSecret and hands what it keeps to the sink of its kind.
func pushSecretStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := secretsv1.NewSecretServiceClient(conn)
	found, err := upstream.CloneSecret(ctx, &secretsv1.CloneSecretRequest{RequestId: "live-push-secret-status"})
	if err != nil {
		return fmt.Errorf("acme.secrets.v1.SecretService/CloneSecret: %w", err)
	}
	record := pushSecretStatusRecord{
		Status:       found.GetResult().GetStatus(),
		CurrencyCode: text.Normalize(found.GetSecret().GetCurrencyCode()),
	}
	sinks := map[string]pushSecretStatusSink{
		"portal-home":              pushSecretStatusPortalHome{client: employeeportalv1.NewPortalHomeServiceClient(conn)},
		"order-amendment-workflow": pushSecretStatusOrderAmendmentWorkflow{client: ordersv1.NewOrderAmendmentWorkflowServiceClient(conn)},
	}
	return routePushSecretStatus(ctx, "portal-home", record, sinks)
}

// pushSecretStatusSink is where pushSecretStatus hands each record.
type pushSecretStatusSink interface {
	Push(ctx context.Context, rec pushSecretStatusRecord) error
}

// pushSecretStatusRecord is what pushSecretStatus keeps of each CloneSecret response.
type pushSecretStatusRecord struct {
	Status       string
	CurrencyCode string
}

// pushSecretStatusPortalHome sends records to acme.employeeportal.v1.PortalHomeService.
type pushSecretStatusPortalHome struct {
	client employeeportalv1.PortalHomeServiceClient
}

func (s pushSecretStatusPortalHome) Push(ctx context.Context, rec pushSecretStatusRecord) error {
	_, err := s.client.SearchPortalHomes(ctx, &employeeportalv1.SearchPortalHomesRequest{Page: &commonv1.PageRequest{PageToken: rec.CurrencyCode}})
	return err
}

// pushSecretStatusOrderAmendmentWorkflow sends records to acme.orders.v1.OrderAmendmentWorkflowService.
type pushSecretStatusOrderAmendmentWorkflow struct {
	client ordersv1.OrderAmendmentWorkflowServiceClient
}

func (s pushSecretStatusOrderAmendmentWorkflow) Push(ctx context.Context, rec pushSecretStatusRecord) error {
	_, err := s.client.InspectOrderAmendmentWorkflow(ctx, &ordersv1.InspectOrderAmendmentWorkflowRequest{OrderAmendmentId: rec.Status})
	return err
}

// routePushSecretStatus hands a record to the sink registered for kind.
func routePushSecretStatus(ctx context.Context, kind string, rec pushSecretStatusRecord, sinks map[string]pushSecretStatusSink) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Push(ctx, rec)
}
