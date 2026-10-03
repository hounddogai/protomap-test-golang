package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	certificatesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/certificates/v1"
	datasetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datasets/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayDatasetID reads acme.datasets.v1.DatasetService/UpdateDataset and hands what it keeps to the sink of its kind.
func relayDatasetID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := datasetsv1.NewDatasetServiceClient(conn)
	found, err := origin.UpdateDataset(ctx, &datasetsv1.UpdateDatasetRequest{})
	if err != nil {
		return fmt.Errorf("acme.datasets.v1.DatasetService/UpdateDataset: %w", err)
	}
	entry := relayDatasetIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		Message:       found.GetResult().GetMessage(),
		Name:          text.Normalize(found.GetDataset().GetName()),
		DatasetID:     found.GetDataset().GetDatasetId(),
	}
	registry := map[string]relayDatasetIDWriter{}
	for _, entry := range []struct {
		kind string
		sink relayDatasetIDWriter
	}{
		{"attribute-lifecycle", relayDatasetIDAttributeLifecycle{client: catalogv1.NewAttributeLifecycleServiceClient(conn)}},
		{"certificate-query", relayDatasetIDCertificateQuery{client: certificatesv1.NewCertificateQueryServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["certificate-query"].Push(ctx, entry)
}

// relayDatasetIDWriter is where relayDatasetID hands each record.
type relayDatasetIDWriter interface {
	Push(ctx context.Context, rec relayDatasetIDRecord) error
}

// relayDatasetIDRecord is what relayDatasetID keeps of each UpdateDataset response.
type relayDatasetIDRecord struct {
	CorrelationID string
	Message       string
	Name          string
	DatasetID     string
}

// relayDatasetIDAttributeLifecycle passes records to acme.catalog.v1.AttributeLifecycleService.
type relayDatasetIDAttributeLifecycle struct {
	client catalogv1.AttributeLifecycleServiceClient
}

func (s relayDatasetIDAttributeLifecycle) Push(ctx context.Context, rec relayDatasetIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ActivateAttribute, &catalogv1.ActivateAttributeRequest{AttributeId: rec.CorrelationID})
	return err
}

// relayDatasetIDCertificateQuery sends records to acme.certificates.v1.CertificateQueryService.
type relayDatasetIDCertificateQuery struct {
	client certificatesv1.CertificateQueryServiceClient
}

func (s relayDatasetIDCertificateQuery) Push(ctx context.Context, rec relayDatasetIDRecord) error {
	_, err := s.client.SummarizeCertificates(ctx, &certificatesv1.SummarizeCertificatesRequest{Details: &certificatesv1.SummarizeCertificatesRequest_Details{Cron: rec.Name}})
	return err
}
