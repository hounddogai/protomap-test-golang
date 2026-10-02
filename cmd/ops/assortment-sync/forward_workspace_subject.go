package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	datahubv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datahub/v1"
	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	suppliersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/suppliers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardWorkspaceSubject reads acme.datahub.v1.WorkspaceService/UpdateWorkspace and hands what it keeps to the sink of its kind.
func forwardWorkspaceSubject(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := datahubv1.NewWorkspaceServiceClient(conn)
	found, err := upstream.UpdateWorkspace(ctx, &datahubv1.UpdateWorkspaceRequest{})
	if err != nil {
		return fmt.Errorf("acme.datahub.v1.WorkspaceService/UpdateWorkspace: %w", err)
	}
	row := forwardWorkspaceSubjectRecord{
		Subject: found.GetWorkspace().GetSubject(),
		Message: found.GetResult().GetMessage(),
	}
	sinks := map[string]forwardWorkspaceSubjectWriter{
		"supplier-query":         forwardWorkspaceSubjectSupplierQuery{client: suppliersv1.NewSupplierQueryServiceClient(conn)},
		"saved-list-calculation": forwardWorkspaceSubjectSavedListCalculation{client: cartv1.NewSavedListCalculationServiceClient(conn)},
		"document-query":         forwardWorkspaceSubjectDocumentQuery{client: documentsv1.NewDocumentQueryServiceClient(conn)},
	}
	return routeForwardWorkspaceSubject(ctx, "saved-list-calculation", row, sinks)
}

// forwardWorkspaceSubjectWriter is where forwardWorkspaceSubject hands each record.
type forwardWorkspaceSubjectWriter interface {
	Write(ctx context.Context, rec forwardWorkspaceSubjectRecord) error
}

// forwardWorkspaceSubjectRecord is what forwardWorkspaceSubject keeps of each UpdateWorkspace response.
type forwardWorkspaceSubjectRecord struct {
	Subject string
	Message string
}

// forwardWorkspaceSubjectSupplierQuery sends records to acme.suppliers.v1.SupplierQueryService.
type forwardWorkspaceSubjectSupplierQuery struct {
	client suppliersv1.SupplierQueryServiceClient
}

func (s forwardWorkspaceSubjectSupplierQuery) Write(ctx context.Context, rec forwardWorkspaceSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekSupplier, &suppliersv1.PeekSupplierRequest{SupplierId: rec.Message})
	return err
}

// forwardWorkspaceSubjectSavedListCalculation passes records to acme.cart.v1.SavedListCalculationService.
type forwardWorkspaceSubjectSavedListCalculation struct {
	client cartv1.SavedListCalculationServiceClient
}

func (s forwardWorkspaceSubjectSavedListCalculation) Write(ctx context.Context, rec forwardWorkspaceSubjectRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainSavedListCalculation, &cartv1.ExplainSavedListCalculationRequest{SavedList: &cartv1.SavedList{Number: rec.Message}})
	return err
}

// forwardWorkspaceSubjectDocumentQuery hands records to acme.documents.v1.DocumentQueryService.
type forwardWorkspaceSubjectDocumentQuery struct {
	client documentsv1.DocumentQueryServiceClient
}

func (s forwardWorkspaceSubjectDocumentQuery) Write(ctx context.Context, rec forwardWorkspaceSubjectRecord) error {
	_, err := s.client.LookupDocument(ctx, &documentsv1.LookupDocumentRequest{DocumentId: rec.Message})
	return err
}

// routeForwardWorkspaceSubject hands a record to the sink registered for kind.
func routeForwardWorkspaceSubject(ctx context.Context, kind string, rec forwardWorkspaceSubjectRecord, sinks map[string]forwardWorkspaceSubjectWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
