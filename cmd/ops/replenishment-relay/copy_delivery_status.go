package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	deliveriesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/deliveries/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	patientsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patients/v1"
	"google.golang.org/grpc"
)

// copyDeliveryStatus reads acme.deliveries.v1.DeliveryService/CreateDelivery and hands what it keeps to the sink of its kind.
func copyDeliveryStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := deliveriesv1.NewDeliveryServiceClient(conn)
	resp, err := reader.CreateDelivery(ctx, &deliveriesv1.CreateDeliveryRequest{RequestId: "main-copy-delivery-status"})
	if err != nil {
		return fmt.Errorf("acme.deliveries.v1.DeliveryService/CreateDelivery: %w", err)
	}
	row := copyDeliveryStatusRecord{
		Status: resp.GetResult().GetStatus(),
		Number: resp.GetDelivery().GetNumber(),
	}
	sinks := map[string]copyDeliveryStatusWriter{
		"partner-webhook-approval": copyDeliveryStatusPartnerWebhookApproval{client: partnerapiv1.NewPartnerWebhookApprovalServiceClient(conn)},
		"customer-approval":        copyDeliveryStatusCustomerApproval{client: customersv1.NewCustomerApprovalServiceClient(conn)},
		"patient-query":            copyDeliveryStatusPatientQuery{client: patientsv1.NewPatientQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "customer-approval" {
			continue
		}
		if err := sink.Forward(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// copyDeliveryStatusWriter is where copyDeliveryStatus hands each record.
type copyDeliveryStatusWriter interface {
	Forward(ctx context.Context, rec copyDeliveryStatusRecord) error
}

// copyDeliveryStatusRecord is what copyDeliveryStatus keeps of each CreateDelivery response.
type copyDeliveryStatusRecord struct {
	Status string
	Number string
}

// copyDeliveryStatusPartnerWebhookApproval sends records to acme.partnerapi.v1.PartnerWebhookApprovalService.
type copyDeliveryStatusPartnerWebhookApproval struct {
	client partnerapiv1.PartnerWebhookApprovalServiceClient
}

func (s copyDeliveryStatusPartnerWebhookApproval) Forward(ctx context.Context, rec copyDeliveryStatusRecord) error {
	_, err := s.client.RejectPartnerWebhook(ctx, &partnerapiv1.RejectPartnerWebhookRequest{PartnerWebhook: &partnerapiv1.PartnerWebhook{CorrelationId: rec.Number}})
	return err
}

// copyDeliveryStatusCustomerApproval passes records to acme.customers.v1.CustomerApprovalService.
type copyDeliveryStatusCustomerApproval struct {
	client customersv1.CustomerApprovalServiceClient
}

func (s copyDeliveryStatusCustomerApproval) Forward(ctx context.Context, rec copyDeliveryStatusRecord) error {
	_, err := s.client.ApproveCustomer(ctx, &customersv1.ApproveCustomerRequest{Reason: rec.Number})
	return err
}

// copyDeliveryStatusPatientQuery hands records to acme.patients.v1.PatientQueryService.
type copyDeliveryStatusPatientQuery struct {
	client patientsv1.PatientQueryServiceClient
}

func (s copyDeliveryStatusPatientQuery) Forward(ctx context.Context, rec copyDeliveryStatusRecord) error {
	_, err := s.client.BrowsePatients(ctx, &patientsv1.BrowsePatientsRequest{Filter: &patientsv1.BrowsePatientsRequest_Filter{OwnerId: rec.Status, Query: rec.Number}})
	return err
}
