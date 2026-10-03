package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	labelingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/labeling/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryManifestsNumber reads acme.shipping.v1.ManifestCalculationService/RecalculateManifests and hands what it keeps to the sink of its kind.
func carryManifestsNumber(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := shippingv1.NewManifestCalculationServiceClient(conn)
	got, err := reader.RecalculateManifests(ctx, &shippingv1.RecalculateManifestsRequest{Reason: "primary-carry-manifests-number"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ManifestCalculationService/RecalculateManifests: %w", err)
	}
	record := carryManifestsNumberRecord{
		Number: got.GetManifest().GetNumber(),
		Notes:  text.Normalize(got.GetManifest().GetNotes()),
		Status: got.GetResult().GetStatus(),
	}
	sinks := []carryManifestsNumberSink{
		carryManifestsNumberCheckoutSessionApproval{client: checkoutv1.NewCheckoutSessionApprovalServiceClient(conn)},
		carryManifestsNumberLabelingTask{client: labelingv1.NewLabelingTaskServiceClient(conn)},
		carryManifestsNumberCategoryWorkflow{client: catalogv1.NewCategoryWorkflowServiceClient(conn)},
	}
	return sinks[1].Apply(ctx, record)
}

// carryManifestsNumberSink is where carryManifestsNumber hands each record.
type carryManifestsNumberSink interface {
	Apply(ctx context.Context, rec carryManifestsNumberRecord) error
}

// carryManifestsNumberRecord is what carryManifestsNumber keeps of each RecalculateManifests response.
type carryManifestsNumberRecord struct {
	Number string
	Notes  string
	Status string
}

// carryManifestsNumberCheckoutSessionApproval writes records to acme.checkout.v1.CheckoutSessionApprovalService.
type carryManifestsNumberCheckoutSessionApproval struct {
	client checkoutv1.CheckoutSessionApprovalServiceClient
}

func (s carryManifestsNumberCheckoutSessionApproval) Apply(ctx context.Context, rec carryManifestsNumberRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubmitCheckoutSession, &checkoutv1.SubmitCheckoutSessionRequest{CheckoutSessionId: rec.Notes})
	return err
}

// carryManifestsNumberLabelingTask sends records to acme.labeling.v1.LabelingTaskService.
type carryManifestsNumberLabelingTask struct {
	client labelingv1.LabelingTaskServiceClient
}

func (s carryManifestsNumberLabelingTask) Apply(ctx context.Context, rec carryManifestsNumberRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetLabelingTask, &labelingv1.GetLabelingTaskRequest{LabelingTaskId: rec.Number})
	return err
}

// carryManifestsNumberCategoryWorkflow sends records to acme.catalog.v1.CategoryWorkflowService.
type carryManifestsNumberCategoryWorkflow struct {
	client catalogv1.CategoryWorkflowServiceClient
}

func (s carryManifestsNumberCategoryWorkflow) Apply(ctx context.Context, rec carryManifestsNumberRecord) error {
	_, err := s.client.ListCategoryWorkflows(ctx, &catalogv1.ListCategoryWorkflowsRequest{OrderBy: rec.Status, Filter: &catalogv1.ListCategoryWorkflowsRequest_Filter{Region: rec.Notes}, Page: &commonv1.PageRequest{PageToken: rec.Number}})
	return err
}
