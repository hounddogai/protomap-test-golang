package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	employeesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employees/v1"
	mediav1 "github.com/hounddogai/protomap-test-golang/gen/acme/media/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillMediaAssetStatus reads acme.media.v1.MediaAssetQueryService/PeekMediaAsset and hands what it keeps to the sink of its kind.
func backfillMediaAssetStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := mediav1.NewMediaAssetQueryServiceClient(conn)
	reply, err := source.PeekMediaAsset(ctx, &mediav1.PeekMediaAssetRequest{MediaAssetId: "nightly-backfill-media-asset-status"})
	if err != nil {
		return fmt.Errorf("acme.media.v1.MediaAssetQueryService/PeekMediaAsset: %w", err)
	}
	record := backfillMediaAssetStatusRecord{
		Status: reply.GetResult().GetStatus(),
		Name:   reply.GetMediaAsset().GetName(),
	}
	for _, sink := range []backfillMediaAssetStatusSink{
		backfillMediaAssetStatusEmployee{client: employeesv1.NewEmployeeServiceClient(conn)},
		backfillMediaAssetStatusPayoutSync{client: paymentsv1.NewPayoutSyncServiceClient(conn)},
	} {
		if err := sink.Push(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// backfillMediaAssetStatusSink is where backfillMediaAssetStatus hands each record.
type backfillMediaAssetStatusSink interface {
	Push(ctx context.Context, rec backfillMediaAssetStatusRecord) error
}

// backfillMediaAssetStatusRecord is what backfillMediaAssetStatus keeps of each PeekMediaAsset response.
type backfillMediaAssetStatusRecord struct {
	Status string
	Name   string
}

// backfillMediaAssetStatusEmployee hands records to acme.employees.v1.EmployeeService.
type backfillMediaAssetStatusEmployee struct {
	client employeesv1.EmployeeServiceClient
}

func (s backfillMediaAssetStatusEmployee) Push(ctx context.Context, rec backfillMediaAssetStatusRecord) error {
	_, err := s.client.UpdateEmployee(ctx, &employeesv1.UpdateEmployeeRequest{Employee: &employeesv1.Employee{EmployeeId: rec.Name}})
	return err
}

// backfillMediaAssetStatusPayoutSync writes records to acme.payments.v1.PayoutSyncService.
type backfillMediaAssetStatusPayoutSync struct {
	client paymentsv1.PayoutSyncServiceClient
}

func (s backfillMediaAssetStatusPayoutSync) Push(ctx context.Context, rec backfillMediaAssetStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListPayoutConflicts, &paymentsv1.ListPayoutConflictsRequest{Page: &commonv1.PageRequest{PageToken: rec.Name}, Filter: &paymentsv1.ListPayoutConflictsRequest_Filter{Query: rec.Status}})
	return err
}
