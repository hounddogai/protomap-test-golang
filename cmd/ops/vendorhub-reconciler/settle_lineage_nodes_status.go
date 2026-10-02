package main

import (
	"context"
	"fmt"

	assetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/assets/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	lineagev1 "github.com/hounddogai/protomap-test-golang/gen/acme/lineage/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// settleLineageNodesStatus reads acme.lineage.v1.LineageNodeQueryService/SummarizeLineageNodes and hands what it keeps to the sink of its kind.
func settleLineageNodesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := lineagev1.NewLineageNodeQueryServiceClient(conn)
	found, err := upstream.SummarizeLineageNodes(ctx, &lineagev1.SummarizeLineageNodesRequest{LineageNodeId: "live-settle-lineage-nodes-status"})
	if err != nil {
		return fmt.Errorf("acme.lineage.v1.LineageNodeQueryService/SummarizeLineageNodes: %w", err)
	}
	record := settleLineageNodesStatusRecord{
		Status:        text.Normalize(found.GetResult().GetStatus()),
		Timezone:      found.GetPeriod().GetTimezone(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Message:       found.GetResult().GetMessage(),
	}
	sinks := map[string]settleLineageNodesStatusWriter{
		"policy-calculation": settleLineageNodesStatusPolicyCalculation{client: insurancev1.NewPolicyCalculationServiceClient(conn)},
		"fixed-asset-query":  settleLineageNodesStatusFixedAssetQuery{client: assetsv1.NewFixedAssetQueryServiceClient(conn)},
	}
	return routeSettleLineageNodesStatus(ctx, "fixed-asset-query", record, sinks)
}

// settleLineageNodesStatusWriter is where settleLineageNodesStatus hands each record.
type settleLineageNodesStatusWriter interface {
	Write(ctx context.Context, rec settleLineageNodesStatusRecord) error
}

// settleLineageNodesStatusRecord is what settleLineageNodesStatus keeps of each SummarizeLineageNodes response.
type settleLineageNodesStatusRecord struct {
	Status        string
	Timezone      string
	CorrelationID string
	Message       string
}

// settleLineageNodesStatusPolicyCalculation hands records to acme.insurance.v1.PolicyCalculationService.
type settleLineageNodesStatusPolicyCalculation struct {
	client insurancev1.PolicyCalculationServiceClient
}

func (s settleLineageNodesStatusPolicyCalculation) Write(ctx context.Context, rec settleLineageNodesStatusRecord) error {
	_, err := s.client.EstimatePolicy(ctx, &insurancev1.EstimatePolicyRequest{Details: &insurancev1.EstimatePolicyRequest_Details{CurrencyCode: rec.CorrelationID}})
	return err
}

// settleLineageNodesStatusFixedAssetQuery sends records to acme.assets.v1.FixedAssetQueryService.
type settleLineageNodesStatusFixedAssetQuery struct {
	client assetsv1.FixedAssetQueryServiceClient
}

func (s settleLineageNodesStatusFixedAssetQuery) Write(ctx context.Context, rec settleLineageNodesStatusRecord) error {
	_, err := s.client.CountFixedAssets(ctx, &assetsv1.CountFixedAssetsRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}, Filter: &assetsv1.CountFixedAssetsRequest_Filter{Region: rec.CorrelationID, OwnerId: rec.Status}})
	return err
}

// routeSettleLineageNodesStatus hands a record to the sink registered for kind.
func routeSettleLineageNodesStatus(ctx context.Context, kind string, rec settleLineageNodesStatusRecord, sinks map[string]settleLineageNodesStatusWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Write(ctx, rec)
}
