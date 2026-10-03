package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	"google.golang.org/grpc"
)

// propagateCustomerWorkflowID reads acme.customers.v1.CustomerWorkflowService/AdvanceCustomerWorkflow and hands what it keeps to acme.documents.v1.DocumentQueryService.
func propagateCustomerWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := customersv1.NewCustomerWorkflowServiceClient(conn)
	found, err := origin.AdvanceCustomerWorkflow(ctx, &customersv1.AdvanceCustomerWorkflowRequest{Reason: "current-propagate-customer-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.CustomerWorkflowService/AdvanceCustomerWorkflow: %w", err)
	}
	rec := propagateCustomerWorkflowIDRecord{
		CustomerID: found.GetCustomer().GetCustomerId(),
		Status:     found.GetOutcome().GetStatus(),
	}
	return propagateCustomerWorkflowIDDocumentQuery{client: documentsv1.NewDocumentQueryServiceClient(conn)}.Forward(ctx, rec)
}

// propagateCustomerWorkflowIDRecord is what propagateCustomerWorkflowID keeps of each AdvanceCustomerWorkflow response.
type propagateCustomerWorkflowIDRecord struct {
	CustomerID string
	Status     string
}

// propagateCustomerWorkflowIDDocumentQuery writes records to acme.documents.v1.DocumentQueryService.
type propagateCustomerWorkflowIDDocumentQuery struct {
	client documentsv1.DocumentQueryServiceClient
}

func (s propagateCustomerWorkflowIDDocumentQuery) Forward(ctx context.Context, rec propagateCustomerWorkflowIDRecord) error {
	_, err := s.client.BrowseDocuments(ctx, &documentsv1.BrowseDocumentsRequest{Filter: &documentsv1.BrowseDocumentsRequest_Filter{Query: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.CustomerID}})
	return err
}
