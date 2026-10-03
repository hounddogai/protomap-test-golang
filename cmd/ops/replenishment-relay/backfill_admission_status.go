package main

import (
	"context"
	"fmt"

	admissionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/admissions/v1"
	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// backfillAdmissionStatus reads acme.admissions.v1.AdmissionService/GetAdmission and hands what it keeps to acme.assets.v1.FixedAssetCalculationService.
func backfillAdmissionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := admissionsv1.NewAdmissionServiceClient(conn)
	found, err := reader.GetAdmission(ctx, &admissionsv1.GetAdmissionRequest{AdmissionId: "nightly-backfill-admission-status"})
	if err != nil {
		return fmt.Errorf("acme.admissions.v1.AdmissionService/GetAdmission: %w", err)
	}
	row := backfillAdmissionStatusRecord{
		Status:      text.Normalize(found.GetResult().GetStatus()),
		Kind:        found.GetAdmission().GetKind(),
		AdmissionID: found.GetAdmission().GetAdmissionId(),
		Message:     found.GetResult().GetMessage(),
	}
	return backfillAdmissionStatusFixedAssetCalculation{client: assetsv1.NewFixedAssetCalculationServiceClient(conn)}.Forward(ctx, row)
}

// backfillAdmissionStatusRecord is what backfillAdmissionStatus keeps of each GetAdmission response.
type backfillAdmissionStatusRecord struct {
	Status      string
	Kind        string
	AdmissionID string
	Message     string
}

// backfillAdmissionStatusFixedAssetCalculation sends records to acme.assets.v1.FixedAssetCalculationService.
type backfillAdmissionStatusFixedAssetCalculation struct {
	client assetsv1.FixedAssetCalculationServiceClient
}

func (s backfillAdmissionStatusFixedAssetCalculation) Forward(ctx context.Context, rec backfillAdmissionStatusRecord) error {
	_, err := s.client.CalculateFixedAsset(ctx, &assetsv1.CalculateFixedAssetRequest{FixedAsset: &assetsv1.FixedAsset{Code: rec.AdmissionID, FixedAssetId: rec.Message}})
	return err
}
